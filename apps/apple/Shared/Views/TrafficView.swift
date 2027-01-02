import SwiftUI

struct TrafficAnalyticsView: View {
    let store: CoreStore
    @State private var mode = 0
    @State private var date = Date()
    @State private var dimension = "process"
    @State private var errorMessage: String?
    @State private var historyEntries: [RtUsage] = []
    @State private var isLoading = false
    @State private var showDatePicker = false

    private var entries: [RtUsage] {
        mode == 0 ? (store.liveTraffic?.entries ?? []) : historyEntries
    }

    private var liveRates: RtTrafficStats? {
        mode == 0 ? store.liveTraffic?.rates : nil
    }

    @MainActor private static let dayFormatter = makeFormatter("yyyy-MM-dd", locale: "en_US_POSIX", gregorian: true)
    @MainActor private static let monthFormatter = makeFormatter("yyyy-MM", locale: "en_US_POSIX", gregorian: true)
    @MainActor private static let dayLabelFormatter = makeFormatter("yyyy年M月d日", locale: "zh_CN", gregorian: false)
    @MainActor private static let monthLabelFormatter = makeFormatter("yyyy年M月", locale: "zh_CN", gregorian: false)

    private static func makeFormatter(_ format: String, locale: String, gregorian: Bool) -> DateFormatter {
        let f = DateFormatter()
        f.locale = Locale(identifier: locale)
        if gregorian {
            f.calendar = Calendar(identifier: .gregorian)
        }
        f.dateFormat = format
        return f
    }

    private var period: String {
        guard mode != 0 else { return "" }
        return (mode == 1 ? Self.dayFormatter : Self.monthFormatter).string(from: date)
    }

    private var periodLabel: String {
        (mode == 1 ? Self.dayLabelFormatter : Self.monthLabelFormatter).string(from: date)
    }

    private var isCurrentPeriod: Bool {
        let cal = Calendar.current
        return mode == 1
            ? cal.isDateInToday(date)
            : cal.isDate(date, equalTo: Date(), toGranularity: .month)
    }

    private var rows: [RtUsage] {
        entries
            .filter { $0.dimension == dimension }
            .sorted { ($0.upload + $0.download) > ($1.upload + $1.download) }
    }

    private var totalBytes: (upload: Int64, download: Int64) {
        if let total = entries.first(where: { $0.dimension == "total" }) {
            return (total.upload, total.download)
        }
        return rows.reduce((Int64(0), Int64(0))) { ($0.0 + $1.upload, $0.1 + $1.download) }
    }

    var body: some View {
        let currentRows = rows
        let maxBytes = currentRows.map { $0.upload + $0.download }.max() ?? 0
        let sumBytes = currentRows.reduce(Int64(0)) { $0 + $1.upload + $1.download }

        Form {
            Section {
                summaryMetrics
            } header: {
                if mode != 0 {
                    periodStepper
                }
            } footer: {
                if let errorMessage, !errorMessage.isEmpty {
                    Text(errorMessage)
                        .foregroundStyle(.red)
                }
            }

            Section {
                if currentRows.isEmpty && isLoading {
                    ProgressView()
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 32)
                } else if currentRows.isEmpty {
                    ContentUnavailableView {
                        Label("暂无流量记录", image: "lucide-arrow-up-down")
                    } description: {
                        Text(mode == 0 ? (store.isConnected ? "产生网络流量后将在此实时显示" : "连接代理后即可查看实时流量") : "该时间段暂无流量记录")
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 24)
                } else {
                    ForEach(Array(currentRows.enumerated()), id: \.element.rowID) { idx, usage in
                        usageRow(rank: idx + 1, usage: usage, maxBytes: maxBytes, sumBytes: sumBytes)
                    }
                }
            } header: {
                HStack {
                    Text("流量排行")
                    Spacer()
                    Picker("维度", selection: $dimension) {
                        Text("进程").tag("process")
                        Text("节点").tag("node")
                        Text("策略组").tag("group")
                    }
                    .labelsHidden()
                    .pickerStyle(.segmented)
                    .controlSize(.small)
                    .fixedSize()
                }
            }
        }
        .formStyle(.grouped)
        .navigationTitle("流量")
        .toolbar {
            ToolbarItem(placement: .principal) {
                Picker("范围", selection: $mode) {
                    Text("实时").tag(0)
                    Text("按日").tag(1)
                    Text("按月").tag(2)
                }
                .pickerStyle(.segmented)
                .frame(maxWidth: 200)
            }
        }
        .task(id: "\(period)|\(store.isMainWindowVisible)|\(store.isConnected)") { [period] in
            errorMessage = nil
            if period.isEmpty {
                guard store.isMainWindowVisible else { return }
                guard store.isConnected else {
                    store.liveTraffic = nil
                    isLoading = false
                    return
                }
                isLoading = store.liveTraffic == nil
                while !Task.isCancelled {
                    do {
                        let live = try await store.apiLive()
                        guard !Task.isCancelled else { return }
                        store.liveTraffic = live
                        errorMessage = nil
                        isLoading = false
                    } catch {
                        guard !Task.isCancelled else { return }
                        errorMessage = error.localizedDescription
                        isLoading = false
                        return
                    }
                }
            } else {
                isLoading = true
                do {
                    let history = try await store.apiHistory(period)
                    guard !Task.isCancelled else { return }
                    historyEntries = history
                    isLoading = false
                } catch {
                    guard !Task.isCancelled else { return }
                    errorMessage = error.localizedDescription
                    historyEntries = []
                    isLoading = false
                }
            }
        }
    }

    private var summaryMetrics: some View {
        let totals = totalBytes
        return HStack(spacing: 0) {
            if mode == 0 {
                metricCell(
                    title: "下载速率",
                    value: liveRates.map { "\(TrafficMonitor.formatBytes(Double($0.downloadRate)))/s" } ?? "–",
                    tint: .accentColor
                )
                Divider().frame(height: 28)
                metricCell(
                    title: "上传速率",
                    value: liveRates.map { "\(TrafficMonitor.formatBytes(Double($0.uploadRate)))/s" } ?? "–",
                    tint: .green
                )
                Divider().frame(height: 28)
                metricCell(
                    title: "活跃总计",
                    value: TrafficMonitor.formatBytes(Double(totals.upload + totals.download)),
                    tint: .primary
                )
            } else {
                metricCell(
                    title: "总下载",
                    value: TrafficMonitor.formatBytes(Double(totals.download)),
                    tint: .accentColor
                )
                Divider().frame(height: 28)
                metricCell(
                    title: "总上传",
                    value: TrafficMonitor.formatBytes(Double(totals.upload)),
                    tint: .green
                )
                Divider().frame(height: 28)
                metricCell(
                    title: "总计",
                    value: TrafficMonitor.formatBytes(Double(totals.upload + totals.download)),
                    tint: .primary
                )
            }
        }
        .padding(.vertical, 4)
    }

    private func metricCell(title: String, value: String, tint: Color) -> some View {
        VStack(spacing: 3) {
            Text(title)
                .font(.caption)
                .foregroundStyle(.secondary)
            Text(value)
                .font(.headline.monospacedDigit())
                .foregroundStyle(tint)
                .lineLimit(1)
        }
        .frame(maxWidth: .infinity)
    }

    private var periodStepper: some View {
        HStack(spacing: 10) {
            Button {
                shiftPeriod(-1)
            } label: {
                Image(systemName: "chevron.left")
            }
            .buttonStyle(.borderless)
            .help(mode == 1 ? "上一天" : "上个月")

            if mode == 1 {
                Button {
                    showDatePicker.toggle()
                } label: {
                    Text(periodLabel)
                        .font(.callout.weight(.medium).monospacedDigit())
                        .foregroundStyle(.primary)
                }
                .buttonStyle(.plain)
                .popover(isPresented: $showDatePicker, arrowEdge: .bottom) {
                    DatePicker("", selection: $date, in: ...Date(), displayedComponents: .date)
                        .datePickerStyle(.graphical)
                        .labelsHidden()
                        .padding(10)
                        .onChange(of: date) { showDatePicker = false }
                }
            } else {
                Text(periodLabel)
                    .font(.callout.weight(.medium).monospacedDigit())
                    .frame(minWidth: 92)
            }

            Button {
                shiftPeriod(1)
            } label: {
                Image(systemName: "chevron.right")
            }
            .buttonStyle(.borderless)
            .disabled(isCurrentPeriod)
            .help(mode == 1 ? "下一天" : "下个月")

            Spacer()

            if !isCurrentPeriod {
                Button(mode == 1 ? "今日" : "本月") {
                    date = Date()
                }
                .buttonStyle(.borderless)
                .font(.callout)
            }
        }
    }

    private func usageRow(rank: Int, usage: RtUsage, maxBytes: Int64, sumBytes: Int64) -> some View {
        let total = usage.upload + usage.download
        let barRatio = maxBytes > 0 ? min(1.0, Double(total) / Double(maxBytes)) : 0
        let percent = sumBytes > 0 ? Int((Double(total) / Double(sumBytes) * 100).rounded()) : 0

        return VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                Text("\(rank)")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.tertiary)
                    .frame(width: 20, alignment: .trailing)

                Text(displayName(for: usage))
                    .font(.callout)
                    .lineLimit(1)
                    .truncationMode(.middle)

                Spacer(minLength: 8)

                Text("↓ \(TrafficMonitor.formatBytes(Double(usage.download)))")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.primary)
                    .frame(width: 74, alignment: .trailing)
                Text("↑ \(TrafficMonitor.formatBytes(Double(usage.upload)))")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.secondary)
                    .frame(width: 74, alignment: .trailing)
                Text("\(percent)%")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.tertiary)
                    .frame(width: 34, alignment: .trailing)
            }

            ProgressView(value: barRatio)
                .padding(.leading, 28)
        }
    }

    private func displayName(for usage: RtUsage) -> String {
        if !usage.name.isEmpty { return usage.name }
        return usage.dimension == "process" ? "未知进程" : "未命名"
    }

    private func shiftPeriod(_ delta: Int) {
        let component: Calendar.Component = mode == 1 ? .day : .month
        guard let next = Calendar.current.date(byAdding: component, value: delta, to: date) else { return }
        date = min(next, Date())
    }
}

private extension RtUsage {
    var rowID: String { "\(dimension)|\(name)" }
}
