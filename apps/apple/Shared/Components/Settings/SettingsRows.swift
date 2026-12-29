import SwiftUI

enum SettingsStyle {
    static let iconWidth: CGFloat = 18
    static let spacing: CGFloat = 10
    static let inset = iconWidth + spacing
}

struct SettingRowLabel: View {
    var icon: String? = nil
    let title: String
    var subtitle: String? = nil

    var body: some View {
        HStack(spacing: SettingsStyle.spacing) {
            if let icon {
                Image(icon)
                    .resizable().scaledToFit()
                    .frame(width: 16, height: 16)
                    .foregroundStyle(.secondary)
                    .frame(width: SettingsStyle.iconWidth, height: SettingsStyle.iconWidth)
                    .accessibilityHidden(true)
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                if let subtitle {
                    Text(subtitle).font(.caption).foregroundStyle(.secondary)
                }
            }
        }
        .padding(.leading, icon == nil ? SettingsStyle.inset : 0)
        .accessibilityElement(children: .combine)
    }
}

struct SettingsRow<Control: View>: View {
    var icon: String? = nil
    let title: String
    var subtitle: String? = nil
    @ViewBuilder let control: () -> Control

    var body: some View {
        HStack(alignment: .center, spacing: 0) {
            SettingRowLabel(icon: icon, title: title, subtitle: subtitle)
            Spacer(minLength: 16)
            control()
        }
        #if os(macOS)
        // Grouped Form supplies the vertical row insets.
        .frame(minHeight: subtitle == nil ? 18 : 30)
        #endif
    }
}

struct SettingsToggle: View {
    var icon: String? = nil
    let title: String
    var subtitle: String? = nil
    @Binding var isOn: Bool

    var body: some View {
        SettingsRow(icon: icon, title: title, subtitle: subtitle) {
            Toggle(title, isOn: $isOn)
                .toggleStyle(.switch)
                .labelsHidden()
                .accessibilityHint(subtitle ?? "")
        }
        .accessibilityElement(children: .combine)
    }
}

struct SettingsLink: View {
    let title: String
    let icon: String?
    var value = ""
    var expanded: Bool? = nil
    let action: () -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        Button(action: action) {
            SettingsRow(icon: icon, title: title) {
                HStack {
                    if !value.isEmpty {
                        Text(value).lineLimit(1).truncationMode(.middle).foregroundStyle(.secondary)
                    }
                    Image(systemName: "chevron.right")
                        .font(.caption.bold())
                        .foregroundStyle(.tertiary)
                        .rotationEffect(.degrees(expanded == true ? 90 : 0))
                        .animation(reduceMotion ? nil : .easeInOut(duration: 0.16), value: expanded)
                        .accessibilityHidden(true)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(title)
        .accessibilityValue(expanded.map { $0 ? "已展开" : "已折叠" } ?? value)
    }
}

struct SettingsDisclosure<Content: View>: View {
    let title: String
    let icon: String
    @ViewBuilder let content: () -> Content
    @State private var expanded = false

    var body: some View {
        SettingsLink(title: title, icon: icon, expanded: expanded) {
            expanded.toggle()
        }
        if expanded { content() }
    }
}

struct SettingsActionRow: View {
    let title: String
    var value = ""
    let button: String
    let action: () -> Void

    var body: some View {
        SettingsRow(title: title) {
            HStack {
                if !value.isEmpty { Text(value).monospacedDigit().foregroundStyle(.secondary) }
                Button(button, action: action)
                    .accessibilityLabel(button + title)
            }
        }
        .controlSize(.small)
    }
}
