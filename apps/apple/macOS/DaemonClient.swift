#if os(macOS)
import Foundation
import Darwin
import os

enum DaemonError: LocalizedError {
    case binaryNotFound
    case userCanceled
    case installFailed(String)
    case socketUnavailable(String)
    case invalidResponse(String)

    var errorDescription: String? {
        switch self {
        case .binaryNotFound:
            return "未在应用包中找到 dit-daemon，请重新运行 ./scripts/apple.sh 构建"
        case .userCanceled:
            return nil
        case .installFailed(let msg):
            return "安装 TUN 后台服务失败：\(msg)"
        case .socketUnavailable(let msg):
            return "无法连接 TUN 后台服务：\(msg)"
        case .invalidResponse(let msg):
            return "TUN 后台服务返回异常：\(msg)"
        }
    }
}

struct DaemonPing: Decodable, Sendable {
    let active: Bool
    let home: String
}

enum DaemonClient {
    static let socketPath = "/var/run/dit.sock"
    static let label = "app.dit.daemon"
    static let installedBinary = "/Library/PrivilegedHelperTools/app.dit.daemon"
    static let installedPlist = "/Library/LaunchDaemons/app.dit.daemon.plist"

    private struct Reply<T: Decodable>: Decodable {
        let data: T?
        let error: String?
    }

    private static func connectSocket(timeoutSeconds: Int? = nil) throws -> Int32 {
        let fd = Darwin.socket(AF_UNIX, SOCK_STREAM, 0)
        guard fd >= 0 else {
            throw DaemonError.socketUnavailable(String(cString: strerror(errno)))
        }
        if let secs = timeoutSeconds {
            var timeout = timeval(tv_sec: secs, tv_usec: 0)
            _ = withUnsafePointer(to: &timeout) {
                setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, $0, socklen_t(MemoryLayout<timeval>.size))
            }
            _ = withUnsafePointer(to: &timeout) {
                setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, $0, socklen_t(MemoryLayout<timeval>.size))
            }
        }
        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)
        let pathBytes = Array(socketPath.utf8)
        let maxLen = MemoryLayout.size(ofValue: addr.sun_path) - 1
        guard pathBytes.count <= maxLen else {
            Darwin.close(fd)
            throw DaemonError.socketUnavailable("socket 路径过长")
        }
        withUnsafeMutablePointer(to: &addr.sun_path) { ptr in
            ptr.withMemoryRebound(to: UInt8.self, capacity: maxLen + 1) { dst in
                for (i, b) in pathBytes.enumerated() { dst[i] = b }
                dst[pathBytes.count] = 0
            }
        }
        let addrLen = socklen_t(MemoryLayout<sa_family_t>.size + pathBytes.count + 1)
        let rc = withUnsafePointer(to: &addr) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { Darwin.connect(fd, $0, addrLen) }
        }
        guard rc == 0 else {
            let err = String(cString: strerror(errno))
            Darwin.close(fd)
            throw DaemonError.socketUnavailable(err)
        }
        return fd
    }

    private static func writeAll(_ fd: Int32, _ data: Data) throws {
        try data.withUnsafeBytes { rawBuf in
            guard let base = rawBuf.baseAddress else { return }
            var sent = 0
            while sent < rawBuf.count {
                let n = Darwin.write(fd, base.advanced(by: sent), rawBuf.count - sent)
                if n <= 0 {
                    throw DaemonError.socketUnavailable(String(cString: strerror(errno)))
                }
                sent += n
            }
        }
    }

    static func send(_ requestData: Data) throws -> Data {
        let fd = try connectSocket(timeoutSeconds: 15)
        defer { Darwin.close(fd) }

        var payload = requestData
        payload.append(0x0A) // '\n'
        try writeAll(fd, payload)

        var response = Data()
        var buf = [UInt8](repeating: 0, count: 8192)
        while true {
            let n = Darwin.read(fd, &buf, buf.count)
            if n < 0 {
                throw DaemonError.socketUnavailable(String(cString: strerror(errno)))
            }
            if n == 0 {
                break
            }
            if let nl = buf[0..<n].firstIndex(of: 0x0A) {
                response.append(contentsOf: buf[0..<nl])
                break
            }
            response.append(contentsOf: buf[0..<n])
        }
        return response
    }

    /// Streams live diagnostic log entries over a dedicated Unix domain socket.
    /// Closing or cancelling the consuming Task immediately closes the socket and
    /// unsubscribes on the daemon side.
    enum LogStreamEvent: Sendable {
        case snapshot([LogEntry])
        case entry(LogEntry)
    }

    static func streamLogs() -> AsyncThrowingStream<LogStreamEvent, Error> {
        AsyncThrowingStream { continuation in
            let fd: Int32
            do {
                fd = try connectSocket()
            } catch {
                continuation.finish(throwing: error)
                return
            }

            let closeOnce = OSAllocatedUnfairLock(initialState: false)
            let closeFD: @Sendable () -> Void = {
                let shouldClose = closeOnce.withLock { closed -> Bool in
                    if closed { return false }
                    closed = true
                    return true
                }
                if shouldClose {
                    Darwin.shutdown(fd, SHUT_RDWR)
                    Darwin.close(fd)
                }
            }

            continuation.onTermination = { _ in closeFD() }

            DispatchQueue.global(qos: .utility).async {
                defer { closeFD() }
                do {
                    try writeAll(fd, Data("{\"method\":\"_daemon_logs\"}\n".utf8))
                } catch {
                    continuation.finish(throwing: error)
                    return
                }

                let decoder = JSONDecoder()
                var pending = Data()
                var buf = [UInt8](repeating: 0, count: 8192)
                var gotSnapshot = false
                while true {
                    let n = Darwin.read(fd, &buf, buf.count)
                    if n <= 0 { break }
                    pending.append(contentsOf: buf[0..<n])
                    while let nl = pending.firstIndex(of: 0x0A) {
                        let line = pending[pending.startIndex..<nl]
                        pending.removeSubrange(pending.startIndex...nl)
                        if !gotSnapshot, let batch = try? decoder.decode([LogEntry].self, from: line) {
                            gotSnapshot = true
                            continuation.yield(.snapshot(batch))
                        } else if let entry = try? decoder.decode(LogEntry.self, from: line) {
                            gotSnapshot = true
                            continuation.yield(.entry(entry))
                        }
                    }
                }
                continuation.finish()
            }
        }
    }

    static func ping() -> DaemonPing? {
        let req = Data(#"{"method":"_daemon_ping"}"#.utf8)
        guard let raw = try? send(req),
              let reply = try? JSONDecoder().decode(Reply<DaemonPing>.self, from: raw) else {
            return nil
        }
        return reply.data
    }

    static var isInstalled: Bool {
        FileManager.default.fileExists(atPath: installedPlist)
    }

    static func isReady() -> Bool {
        guard let bundled = Bundle.main.url(forResource: "dit-daemon", withExtension: nil)?.path,
              FileManager.default.contentsEqual(atPath: bundled, andPath: installedBinary) else {
            return false
        }
        return ping() != nil
    }

    static func open(home: String) throws {
        struct OpenReq: Encodable {
            let method = "_daemon_open"
            let params: Params
            struct Params: Encodable { let home: String }
        }
        let req = try JSONEncoder().encode(OpenReq(params: .init(home: home)))
        let raw = try send(req)
        let reply = try JSONDecoder().decode(Reply<Bool>.self, from: raw)
        if let err = reply.error {
            throw DaemonError.invalidResponse(err)
        }
    }

    static func stop() throws {
        let req = Data(#"{"method":"_daemon_stop"}"#.utf8)
        let raw = try send(req)
        let reply = try JSONDecoder().decode(Reply<Bool>.self, from: raw)
        if let err = reply.error {
            throw DaemonError.invalidResponse(err)
        }
    }

    static func ensureInstalledAndRunning() async throws {
        if isReady() { return }
        try await Task.detached {
            try installSync()
        }.value

        for _ in 0..<30 {
            if isReady() { return }
            try await Task.sleep(for: .milliseconds(100))
        }
        throw DaemonError.socketUnavailable("后台服务启动超时")
    }

    static func uninstall() async throws {
        try? stop()
        try await Task.detached {
            try uninstallSync()
        }.value
    }

    private static func installSync() throws {
        guard let srcURL = Bundle.main.url(forResource: "dit-daemon", withExtension: nil) else {
            throw DaemonError.binaryNotFound
        }

        let currentUID = String(Darwin.getuid())
        let plistContent = """
        <?xml version="1.0" encoding="UTF-8"?>
        <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
        <plist version="1.0">
        <dict>
            <key>Label</key>
            <string>\(label)</string>
            <key>ProgramArguments</key>
            <array>
                <string>\(installedBinary)</string>
                <string>-socket</string>
                <string>\(socketPath)</string>
                <string>-uid</string>
                <string>\(currentUID)</string>
            </array>
            <key>RunAtLoad</key>
            <true/>
            <key>KeepAlive</key>
            <true/>
            <key>StandardErrorPath</key>
            <string>/var/log/dit-daemon.log</string>
            <key>StandardOutPath</key>
            <string>/var/log/dit-daemon.log</string>
        </dict>
        </plist>
        """

        let tmpPlist = FileManager.default.temporaryDirectory
            .appendingPathComponent("app.dit.daemon.plist")
        try plistContent.write(to: tmpPlist, atomically: true, encoding: .utf8)

        let shellCmd = [
            "mkdir -p /Library/PrivilegedHelperTools /Library/LaunchDaemons",
            "launchctl bootout system/\(label) 2>/dev/null || true",
            "cp '\(srcURL.path)' '\(installedBinary)'",
            "chown root:wheel '\(installedBinary)'",
            "chmod 755 '\(installedBinary)'",
            "cp '\(tmpPlist.path)' '\(installedPlist)'",
            "chown root:wheel '\(installedPlist)'",
            "chmod 644 '\(installedPlist)'",
            "launchctl bootstrap system '\(installedPlist)'"
        ].joined(separator: " && ")

        let escaped = shellCmd
            .replacingOccurrences(of: "\\", with: "\\\\")
            .replacingOccurrences(of: "\"", with: "\\\"")
        let script = "do shell script \"\(escaped)\" with administrator privileges"

        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: "/usr/bin/osascript")
        proc.arguments = ["-e", script]
        let errPipe = Pipe()
        proc.standardError = errPipe
        try proc.run()
        proc.waitUntilExit()

        try? FileManager.default.removeItem(at: tmpPlist)

        if proc.terminationStatus != 0 {
            let errData = errPipe.fileHandleForReading.readDataToEndOfFile()
            let errMsg = String(data: errData, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? "用户取消或权限不足"
            if errMsg.contains("-128") || errMsg.localizedCaseInsensitiveContains("User canceled") {
                throw DaemonError.userCanceled
            }
            throw DaemonError.installFailed(errMsg)
        }
    }

    private static func uninstallSync() throws {
        let shellCmd = [
            "launchctl bootout system/\(label) 2>/dev/null || true",
            "rm -f '\(installedPlist)' '\(installedBinary)' '\(socketPath)'"
        ].joined(separator: " && ")

        let escaped = shellCmd
            .replacingOccurrences(of: "\\", with: "\\\\")
            .replacingOccurrences(of: "\"", with: "\\\"")
        let script = "do shell script \"\(escaped)\" with administrator privileges"

        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: "/usr/bin/osascript")
        proc.arguments = ["-e", script]
        let errPipe = Pipe()
        proc.standardError = errPipe
        try proc.run()
        proc.waitUntilExit()

        if proc.terminationStatus != 0 {
            let errData = errPipe.fileHandleForReading.readDataToEndOfFile()
            let errMsg = String(data: errData, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? "用户取消或权限不足"
            if errMsg.contains("-128") || errMsg.localizedCaseInsensitiveContains("User canceled") {
                throw DaemonError.userCanceled
            }
            throw DaemonError.installFailed(errMsg)
        }
    }
}
#endif
