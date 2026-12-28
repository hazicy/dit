import SwiftUI
#if os(macOS)
import AppKit
#else
import UIKit
#endif

enum Clipboard {
    static func copy(_ text: String) {
        #if os(macOS)
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
        #else
        UIPasteboard.general.string = text
        #endif
    }
}

struct DitCard<Content: View>: View {
    var cornerRadius: CGFloat = 12
    var padding: EdgeInsets = EdgeInsets(top: 14, leading: 18, bottom: 14, trailing: 18)
    @ViewBuilder let content: Content

    private var surfaceColor: Color {
        #if os(macOS)
        Color(nsColor: .controlBackgroundColor)
        #else
        Color(uiColor: .secondarySystemGroupedBackground)
        #endif
    }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        content
            .padding(padding)
            .background(surfaceColor, in: shape)
            .overlay(shape.strokeBorder(Color.primary.opacity(0.08), lineWidth: 1))
    }
}

extension View {
    @ViewBuilder
    func ditProminentButton(tint: Color = .accentColor) -> some View {
        if #available(macOS 26.0, iOS 26.0, *) {
            self.buttonStyle(.glassProminent).tint(tint)
        } else {
            self.buttonStyle(.borderedProminent).tint(tint)
        }
    }
}

struct StatusDot: View {
    let isConnected: Bool
    var size: CGFloat = 10

    var body: some View {
        Circle()
            .fill(isConnected ? Color.green : Color.secondary.opacity(0.45))
            .frame(width: size, height: size)
    }
}

struct DelayBadge: View {
    let delay: Int64?
    var action: (() -> Void)?

    private var text: String {
        guard let delay else { return "测速" }
        return delay > 0 ? "\(delay) ms" : "超时"
    }

    private var color: Color {
        guard let delay else { return .secondary }
        if delay <= 0 { return .secondary }
        if delay < 150 { return .green }
        if delay < 400 { return .orange }
        return .red
    }

    var body: some View {
        if let action {
            Button(action: action) {
                Text(text)
                    .font(.caption.weight(.semibold))
                    .monospacedDigit()
                    .foregroundStyle(color)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
        } else {
            Text(text)
                .font(.caption.weight(.semibold))
                .monospacedDigit()
                .foregroundStyle(color)
        }
    }
}

struct ToastBanner: View {
    let message: String

    var body: some View {
        if #available(macOS 26.0, iOS 26.0, *) {
            Text(message)
                .font(.callout.weight(.medium))
                .padding(.horizontal, 18)
                .padding(.vertical, 9)
                .glassEffect(.regular, in: Capsule())
                .transition(.move(edge: .bottom).combined(with: .opacity))
        } else {
            Text(message)
                .font(.callout.weight(.medium))
                .foregroundStyle(.background)
                .padding(.horizontal, 18)
                .padding(.vertical, 9)
                .background(Color.primary.opacity(0.88), in: Capsule())
                .shadow(color: .black.opacity(0.15), radius: 8, y: 4)
                .transition(.move(edge: .bottom).combined(with: .opacity))
        }
    }
}
