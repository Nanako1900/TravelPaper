// App 图标：把网页图标（frontend/public/favicon.svg，和 frontend/public/icons/icon-512.png 同一个图形）画成 1024×1024，
// 不透明、sRGB、直角（圆角由系统裁）。图形和颜色都照网页，不另外设计。
//   swift ios/scripts/app-icon.swift ios/TravelPaper/Resources/Assets.xcassets/AppIcon.appiconset/icon-1024.png
import AppKit

guard CommandLine.arguments.count == 2 else {
    FileHandle.standardError.write(Data("usage: app-icon.swift <out.png>\n".utf8))
    exit(2)
}
let size = 1024
guard let context = CGContext(data: nil, width: size, height: size, bitsPerComponent: 8, bytesPerRow: 0,
                              space: CGColorSpace(name: CGColorSpace.sRGB)!,
                              bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue) else { exit(1) }
func sRGB(_ r: CGFloat, _ g: CGFloat, _ b: CGFloat) -> CGColor {
    CGColor(colorSpace: CGColorSpace(name: CGColorSpace.sRGB)!, components: [r / 255, g / 255, b / 255, 1])!
}
context.setFillColor(sRGB(0x14, 0x18, 0x1F))
context.fill(CGRect(x: 0, y: 0, width: size, height: size))
// favicon.svg 的坐标：32×32，外框 (8,7)–(24,25)、圆角 2，中间一道竖线，白色线条宽 2。
context.scaleBy(x: CGFloat(size) / 32, y: CGFloat(size) / 32)
context.setStrokeColor(sRGB(0xFF, 0xFF, 0xFF))
context.setLineWidth(2)
context.setLineJoin(.round)
context.addPath(CGPath(roundedRect: CGRect(x: 8, y: 7, width: 16, height: 18), cornerWidth: 2, cornerHeight: 2, transform: nil))
context.move(to: CGPoint(x: 16, y: 7))
context.addLine(to: CGPoint(x: 16, y: 25))
context.strokePath()
guard let image = context.makeImage(),
      let png = NSBitmapImageRep(cgImage: image).representation(using: .png, properties: [:]) else { exit(1) }
try png.write(to: URL(fileURLWithPath: CommandLine.arguments[1]))
