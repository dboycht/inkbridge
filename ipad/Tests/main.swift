import CoreGraphics

for zoom: CGFloat in [1, 2, 3, 4] {
  for scale: CGFloat in [1, 2, 3] {
    for size in [
      CGSize(width: 2360, height: 1640), CGSize(width: 1640, height: 2360),
      CGSize(width: 1301, height: 915),
    ] {
      let bounds = CGRect(x: 0, y: 0, width: size.width / scale, height: size.height / scale)
      let viewport = PixelViewport(
        bounds: bounds, sourceWidth: 2560, sourceHeight: 1600, displayScale: scale, zoom: zoom)
      for delta: CGFloat in [0, 0.5, 50.3, 823, 10000] {
        let origin = CGPoint(x: -delta, y: -delta)
        let r = viewport.request(at: origin)
        let d = viewport.alignedRect(at: origin)
        let p = viewport.sourcePoint(for: .zero, in: d)
        precondition(
          abs(p.x * 2559 - CGFloat(r.x)) < 0.001 && abs(p.y * 1599 - CGFloat(r.y)) < 0.001)
        precondition(r.w == Int(ceil(size.width / zoom)) && r.h == Int(ceil(size.height / zoom)))
        if delta == 10000 {
          precondition(r.x + min(2560, r.w) == 2560 && r.y + min(1600, r.h) == 1600)
        }
      }
    }
  }
}
print("PASS")
