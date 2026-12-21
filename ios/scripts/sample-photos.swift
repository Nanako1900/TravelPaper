// 画十张示例风景照（一座山、一个月亮，没有人），写成带 EXIF 拍摄时刻的 JPEG，给界面测试放进模拟器的相册。
// 字节每次一样（同样的画法和参数），文件名 tp-sample-01.jpg … tp-sample-10.jpg。
//   swift scripts/sample-photos.swift <输出目录>
import CoreGraphics
import Foundation
import ImageIO
import UniformTypeIdentifiers

let out = URL(fileURLWithPath: CommandLine.arguments.count > 1 ? CommandLine.arguments[1] : "build/sample-photos")
try FileManager.default.createDirectory(at: out, withIntermediateDirectories: true)

func color(_ r: Int, _ g: Int, _ b: Int) -> CGColor {
    CGColor(srgbRed: CGFloat(r) / 255, green: CGFloat(g) / 255, blue: CGFloat(b) / 255, alpha: 1)
}

for i in 1...10 {
    let w = 1200, h = 900
    let ctx = CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: 0,
                        space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)!
    let hue = i * 23
    ctx.setFillColor(color(120 + hue % 100, 160 + (hue * 3) % 80, 200 - hue % 90))
    ctx.fill(CGRect(x: 0, y: 0, width: w, height: h))
    ctx.setFillColor(color(60 + (hue * 2) % 80, 90 + hue % 60, 70 + (hue * 5) % 90))
    ctx.move(to: CGPoint(x: 0, y: 0))
    ctx.addLine(to: CGPoint(x: 0, y: 300 + i * 10))
    ctx.addLine(to: CGPoint(x: 200 + i * 60, y: 620 - i * 8))
    ctx.addLine(to: CGPoint(x: w, y: 280))
    ctx.addLine(to: CGPoint(x: w, y: 0))
    ctx.fillPath()
    ctx.setFillColor(color(250, 245, 215))
    ctx.fillEllipse(in: CGRect(x: 820 - i * 30, y: 660, width: 130, height: 130))
    let image = ctx.makeImage()!
    let name = String(format: "tp-sample-%02d.jpg", i)
    let dest = CGImageDestinationCreateWithURL(out.appending(path: name) as CFURL, UTType.jpeg.identifier as CFString, 1, nil)!
    let exif: [CFString: Any] = [
        kCGImagePropertyExifDateTimeOriginal: String(format: "2026:12:11 10:%02d:00", i),
        kCGImagePropertyExifOffsetTimeOriginal: "+09:00",
    ]
    CGImageDestinationAddImage(dest, image, [kCGImageDestinationLossyCompressionQuality: 0.8,
                                             kCGImagePropertyExifDictionary: exif] as CFDictionary)
    guard CGImageDestinationFinalize(dest) else { fatalError("写不出 \(name)") }
}
print("wrote 10 sample photos to \(out.path)")
