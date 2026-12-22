#if DEBUG
import CoreGraphics
import Foundation
import ImageIO
import UniformTypeIdentifiers

/// 只在调试版：画出来的示例图（纯色，或者一座山和一个月亮的风景；没有人），给单元测试和界面测试用。
/// 不从网上拿图，不放二进制文件进仓库。
enum SamplePhotos {
    /// 一张图的字节：`type` 是 PNG、JPEG 或 HEIC；`taken` 写进 EXIF（带时区）。
    static func make(width: Int, height: Int, rgb: (Int, Int, Int), type: UTType = .png, landscape: Bool = false,
                     taken: String? = nil, orientation: Int = 1) -> Data? {
        guard let ctx = CGContext(data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: 0,
                                  space: CGColorSpace(name: CGColorSpace.sRGB)!,
                                  bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue) else { return nil }
        let color = { (r: Int, g: Int, b: Int) in
            CGColor(srgbRed: CGFloat(r) / 255, green: CGFloat(g) / 255, blue: CGFloat(b) / 255, alpha: 1)
        }
        ctx.setFillColor(color(rgb.0, rgb.1, rgb.2))
        ctx.fill(CGRect(x: 0, y: 0, width: width, height: height))
        if landscape {
            let w = CGFloat(width), h = CGFloat(height)
            ctx.setFillColor(color(rgb.0 / 2, rgb.1 / 2 + 40, rgb.2 / 3))
            ctx.move(to: CGPoint(x: 0, y: 0))
            ctx.addLine(to: CGPoint(x: 0, y: h * 0.35))
            ctx.addLine(to: CGPoint(x: w * 0.45, y: h * 0.7))
            ctx.addLine(to: CGPoint(x: w, y: h * 0.3))
            ctx.addLine(to: CGPoint(x: w, y: 0))
            ctx.fillPath()
            ctx.setFillColor(color(250, 245, 215))
            ctx.fillEllipse(in: CGRect(x: w * 0.68, y: h * 0.72, width: w * 0.14, height: w * 0.14))
        }
        guard let image = ctx.makeImage() else { return nil }
        let data = NSMutableData()
        guard let dest = CGImageDestinationCreateWithData(data, type.identifier as CFString, 1, nil) else { return nil }
        var props: [CFString: Any] = [kCGImagePropertyOrientation: orientation]
        if type != .png { props[kCGImageDestinationLossyCompressionQuality] = 0.8 }
        if let taken {
            // "2026:12:11 09:30:00+09:00"
            props[kCGImagePropertyExifDictionary] = [
                kCGImagePropertyExifDateTimeOriginal: String(taken.prefix(19)),
                kCGImagePropertyExifOffsetTimeOriginal: String(taken.dropFirst(19)),
            ] as [CFString: Any]
        }
        CGImageDestinationAddImage(dest, image, props as CFDictionary)
        guard CGImageDestinationFinalize(dest) else { return nil }
        return data as Data
    }

    /// 界面测试 `TP_PICKER_SAMPLES`：「示例-湖.png:120,170,210;示例-山.png:210,170,120」，每一项一张 64×48 的纯色图
    /// （网页规格截图 samplePng 的两张）；扩展名是 jpg 时画一张 640×480 的风景 JPEG。
    static func files(spec: String) -> [(name: String, data: Data)] {
        spec.split(separator: ";").compactMap { entry in
            let parts = entry.split(separator: ":", maxSplits: 1).map(String.init)
            guard parts.count == 2 else { return nil }
            let rgb = parts[1].split(separator: ",").compactMap { Int($0) }
            guard rgb.count == 3 else { return nil }
            let jpeg = parts[0].lowercased().hasSuffix(".jpg")
            let data = jpeg
                ? make(width: 640, height: 480, rgb: (rgb[0], rgb[1], rgb[2]), type: .jpeg, landscape: true)
                : make(width: 64, height: 48, rgb: (rgb[0], rgb[1], rgb[2]))
            return data.map { (parts[0], $0) }
        }
    }
}
#endif
