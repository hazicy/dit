import SwiftUI

struct TrafficSparkline: View {
    let samples: [Double]
    let color: Color

    var body: some View {
        GeometryReader { geo in
            let maxVal = max(samples.max() ?? 0, 1)
            let count = max(samples.count, 2)
            let stepX = geo.size.width / CGFloat(count - 1)
            let height = geo.size.height

            ZStack(alignment: .bottom) {
                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(height: 1)

                Path { path in
                    path.move(to: CGPoint(x: 0, y: height))
                    for (idx, sample) in samples.enumerated() {
                        let x = CGFloat(idx) * stepX
                        let y = height - CGFloat(sample / maxVal) * (height - 2)
                        path.addLine(to: CGPoint(x: x, y: y))
                    }
                    path.addLine(to: CGPoint(x: geo.size.width, y: height))
                    path.closeSubpath()
                }
                .fill(
                    LinearGradient(
                        colors: [color.opacity(0.28), color.opacity(0)],
                        startPoint: .top,
                        endPoint: .bottom
                    )
                )

                Path { path in
                    for (idx, sample) in samples.enumerated() {
                        let x = CGFloat(idx) * stepX
                        let y = height - CGFloat(sample / maxVal) * (height - 2)
                        if idx == 0 {
                            path.move(to: CGPoint(x: x, y: y))
                        } else {
                            path.addLine(to: CGPoint(x: x, y: y))
                        }
                    }
                }
                .stroke(color, style: StrokeStyle(lineWidth: 1.6, lineCap: .round, lineJoin: .round))
            }
        }
        .frame(height: 36)
    }
}
