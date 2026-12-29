import CoreGraphics

struct ViewRequest: Encodable, Equatable {
    let x, y, w, h: Int
    var limit = 60
}

struct PixelViewport {
    let bounds: CGRect
    let sourceWidth: Int
    let sourceHeight: Int
    let displayScale: CGFloat

    var zoom: CGFloat = 2
    var block: CGFloat { zoom / displayScale }

    func request(at origin: CGPoint) -> ViewRequest {
        let desktop = rect(at: origin)
        // Snap to whole source pixels. Keep the requested size stable
        // during pans, including at the far edge of the desktop.
        let w = max(1, Int(ceil((bounds.width * displayScale).rounded() / zoom)))
        let h = max(1, Int(ceil((bounds.height * displayScale).rounded() / zoom)))
        return ViewRequest(
            x: max(0, min(sourceWidth - w, Int(((bounds.minX - desktop.minX) / block).rounded()))),
            y: max(0, min(sourceHeight - h, Int(((bounds.minY - desktop.minY) / block).rounded()))),
            w: w, h: h
        )
    }

    func alignedRect(at origin: CGPoint) -> CGRect {
        let view = request(at: origin)
        var result = rect(at: origin)
        if width > bounds.width { result.origin.x = bounds.minX - CGFloat(view.x) * block }
        if height > bounds.height { result.origin.y = bounds.minY - CGFloat(view.y) * block }
        return result
    }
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
            // At 3x the two-pixel block is a repeating fraction in points.
            let pixel = min(last, max(0, floor((position - start) / block + 1e-8)))
            return pixel / max(1, last)
        }
        return CGPoint(
            x: axis(point.x, rect.minX, sourceWidth),
            y: axis(point.y, rect.minY, sourceHeight)
        )
    }
}
