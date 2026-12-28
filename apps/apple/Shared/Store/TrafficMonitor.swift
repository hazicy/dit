import Foundation
import Observation

@MainActor
@Observable
final class TrafficMonitor {
    static let maxSamples = 32

    private(set) var downloadSpeed: String = "—"
    private(set) var uploadSpeed: String = "—"
    private(set) var totalTraffic: String = "0 B"
    private(set) var duration: String = "00:00:00"
    private(set) var downloadHistory: [Double] = Array(repeating: 0, count: maxSamples)
    private(set) var uploadHistory: [Double] = Array(repeating: 0, count: maxSamples)

    private var connectedAt: Date?
    private var lastSampleAt: Date?
    private var lastUp: Int64 = 0
    private var lastDown: Int64 = 0
    private var sessionBytes: Double = 0

    func reset() {
        connectedAt = Date()
        lastSampleAt = nil
        lastUp = 0
        lastDown = 0
        sessionBytes = 0
        downloadSpeed = "—"
        uploadSpeed = "—"
        totalTraffic = "0 B"
        duration = "00:00:00"
        downloadHistory = Array(repeating: 0, count: Self.maxSamples)
        uploadHistory = Array(repeating: 0, count: Self.maxSamples)
    }

    func clear() {
        connectedAt = nil
        lastSampleAt = nil
        downloadSpeed = "—"
        uploadSpeed = "—"
        duration = "00:00:00"
        downloadHistory = Array(repeating: 0, count: Self.maxSamples)
        uploadHistory = Array(repeating: 0, count: Self.maxSamples)
    }

    func record(upload: Int64, download: Int64, now: Date = Date()) {
        if let start = connectedAt {
            let elapsed = max(0, Int(now.timeIntervalSince(start)))
            duration = String(format: "%02d:%02d:%02d", elapsed / 3600, (elapsed % 3600) / 60, elapsed % 60)
        }
        if let prev = lastSampleAt {
            let seconds = now.timeIntervalSince(prev)
            if seconds > 0.05 {
                let received = Double(download >= lastDown ? download - lastDown : download)
                let sent = Double(upload >= lastUp ? upload - lastUp : upload)
                let downRate = received / seconds
                let upRate = sent / seconds

                sessionBytes += received + sent
                totalTraffic = Self.formatBytes(sessionBytes)
                downloadSpeed = Self.formatBytes(downRate) + "/s"
                uploadSpeed = Self.formatBytes(upRate) + "/s"

                downloadHistory.append(downRate)
                if downloadHistory.count > Self.maxSamples { downloadHistory.removeFirst() }
                uploadHistory.append(upRate)
                if uploadHistory.count > Self.maxSamples { uploadHistory.removeFirst() }
            }
        }
        lastSampleAt = now
        lastUp = upload
        lastDown = download
    }

    nonisolated static func formatBytes(_ bytes: Double) -> String {
        let units = ["B", "KB", "MB", "GB", "TB"]
        var value = max(0, bytes)
        var index = 0
        while value >= 1024 && index < units.count - 1 {
            value /= 1024
            index += 1
        }
        if value >= 100 || index == 0 {
            return String(format: "%.0f %@", value, units[index])
        }
        return String(format: "%.1f %@", value, units[index])
    }
}
