import CoreGraphics

struct PixelViewport {
    let bounds: CGRect
    let sourceWidth: Int
    let sourceHeight: Int
    let displayScale: CGFloat

    private var block: CGFloat { 2 / displayScale }
    private var width: CGFloat { CGFloat(sourceWidth) * block }
    private var height: CGFloat { CGFloat(sourceHeight) * block }

    func clamp(_ origin: CGPoint) -> CGPoint {
        func axis(_ position: CGFloat, _ viewport: CGFloat, _ image: CGFloat) -> CGFloat {
            guard image > viewport else { return (viewport - image) / 2 }
            return min(0, max(viewport - image, position))
        }
        return CGPoint(
            x: bounds.minX + axis(origin.x - bounds.minX, bounds.width, width),
            y: bounds.minY + axis(origin.y - bounds.minY, bounds.height, height)
        )
    }

    func rect(at origin: CGPoint) -> CGRect {
        let clamped = clamp(origin)
        return CGRect(
            x: (clamped.x * displayScale).rounded() / displayScale,
            y: (clamped.y * displayScale).rounded() / displayScale,
            width: width, height: height
        )
    }

    func sourcePoint(for point: CGPoint, in rect: CGRect) -> CGPoint {
        func axis(_ position: CGFloat, _ start: CGFloat, _ count: Int) -> CGFloat {
            let last = CGFloat(count - 1)
            let pixel = min(last, max(0, floor((position - start) / block)))
            return pixel / max(1, last)
        }
        return CGPoint(
            x: axis(point.x, rect.minX, sourceWidth),
            y: axis(point.y, rect.minY, sourceHeight)
        )
    }
}
