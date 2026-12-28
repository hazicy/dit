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

extension View {
    @ViewBuilder
    func ditProminentButton(tint: Color = .accentColor) -> some View {
        if #available(macOS 26.0, iOS 26.0, *) {
            self
                .buttonStyle(.glassProminent)
                .buttonBorderShape(.roundedRectangle)
                .tint(tint)
        } else {
            self
                .buttonStyle(.borderedProminent)
                .buttonBorderShape(.roundedRectangle)
                .tint(tint)
        }
    }
}

struct StatusDot: View {
    let isConnected: Bool
    var size: CGFloat = 9
    @State private var pulse = false

    var body: some View {
        ZStack {
            if isConnected {
                Circle()
                    .fill(.green.opacity(0.3))
                    .frame(width: size * 2, height: size * 2)
                    .scaleEffect(pulse ? 1.15 : 0.75)
                    .opacity(pulse ? 0.15 : 0.65)
                    .animation(.easeInOut(duration: 1.6).repeatForever(autoreverses: true), value: pulse)
            }
            Circle()
                .fill(isConnected ? AnyShapeStyle(.green) : AnyShapeStyle(.tertiary))
                .frame(width: size, height: size)
        }
        .frame(width: size * 1.6, height: size * 1.6)
        .onAppear { pulse = isConnected }
        .onChange(of: isConnected) { _, newValue in pulse = newValue }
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
        guard let delay, delay > 0 else { return .secondary }
        if delay < 150 { return .green }
        if delay < 400 { return .orange }
        return .red
    }

    private var label: some View {
        Text(text)
            .font(.caption2.weight(.medium))
            .monospacedDigit()
            .foregroundStyle(color)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 4))
    }

    var body: some View {
        if let action {
            Button(action: action) { label }
                .buttonStyle(.plain)
        } else {
            label
        }
    }
}

struct ToastBanner: View {
    let message: String

    var body: some View {
        if #available(macOS 26.0, iOS 26.0, *) {
            Text(message)
                .font(.callout.weight(.medium))
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
                .glassEffect(.regular, in: .capsule)
                .transition(.move(edge: .bottom).combined(with: .opacity))
        } else {
            Text(message)
                .font(.callout.weight(.medium))
                .foregroundStyle(.background)
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
                .background(.primary.opacity(0.88), in: .capsule)
                .shadow(color: .black.opacity(0.15), radius: 8, y: 4)
                .transition(.move(edge: .bottom).combined(with: .opacity))
        }
    }
}
