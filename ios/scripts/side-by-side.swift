// 网页版参考图和模拟器截图左右并排，给 PR 评论和自查用。
//   swift scripts/side-by-side.swift <段名> <输出目录> [状态名…]
// 左：docs/design/reference/<段名>/<状态>.png（@2x，390 宽）；右：ios/Screenshots/<段名>/<状态>.png。
// 两边缩到同样宽度（390 点 @1x），顶端对齐；不改原图。
import AppKit
import Foundation

let args = CommandLine.arguments.dropFirst()
guard args.count >= 2 else {
    FileHandle.standardError.write("usage: side-by-side.swift <segment> <out-dir> [state…]\n".data(using: .utf8)!)
    exit(2)
}
let segment = args[args.startIndex]
let out = URL(fileURLWithPath: args[args.startIndex + 1])
let ios = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
let refDir = ios.deletingLastPathComponent().appending(path: "docs/design/reference/\(segment)")
let simDir = ios.appending(path: "Screenshots/\(segment)")
var states = Array(args.dropFirst(2))
if states.isEmpty {
    states = ((try? FileManager.default.contentsOfDirectory(atPath: simDir.path)) ?? [])
        .filter { $0.hasSuffix(".png") }.map { String($0.dropLast(4)) }.sorted()
}
try FileManager.default.createDirectory(at: out, withIntermediateDirectories: true)

func image(_ url: URL) -> CGImage? {
    guard let src = CGImageSourceCreateWithURL(url as CFURL, nil) else { return nil }
    return CGImageSourceCreateImageAtIndex(src, 0, nil)
}

let width = 390.0, gap = 16.0, label = 28.0
for state in states {
    let left = image(refDir.appending(path: "\(state).png"))
    let right = image(simDir.appending(path: "\(state).png"))
    guard left != nil || right != nil else { continue }
    func scaled(_ img: CGImage?) -> CGSize {
        guard let img else { return CGSize(width: width, height: 100) }
        return CGSize(width: width, height: Double(img.height) * width / Double(img.width))
    }
    let l = scaled(left), r = scaled(right)
    let h = max(l.height, r.height) + label
    let size = CGSize(width: width * 2 + gap, height: min(h, 2400))
    let ctx = CGContext(data: nil, width: Int(size.width), height: Int(size.height), bitsPerComponent: 8,
                        bytesPerRow: 0, space: CGColorSpace(name: CGColorSpace.sRGB)!,
                        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
    ctx.setFillColor(CGColor(gray: 1, alpha: 1))
    ctx.fill(CGRect(origin: .zero, size: size))
    ctx.interpolationQuality = .high
    if let left { ctx.draw(left, in: CGRect(x: 0, y: size.height - label - l.height, width: l.width, height: l.height)) }
    if let right {
        ctx.draw(right, in: CGRect(x: width + gap, y: size.height - label - r.height, width: r.width, height: r.height))
    }
    let ns = NSGraphicsContext(cgContext: ctx, flipped: false)
    NSGraphicsContext.current = ns
    let attrs: [NSAttributedString.Key: Any] = [.font: NSFont.systemFont(ofSize: 13), .foregroundColor: NSColor.gray]
    NSAttributedString(string: "网页 \(state)", attributes: attrs).draw(at: CGPoint(x: 4, y: size.height - 20))
    NSAttributedString(string: "iOS \(state)", attributes: attrs).draw(at: CGPoint(x: width + gap + 4, y: size.height - 20))
    let dest = CGImageDestinationCreateWithURL(out.appending(path: "\(state).png") as CFURL, "public.png" as CFString, 1, nil)!
    CGImageDestinationAddImage(dest, ctx.makeImage()!, nil)
    CGImageDestinationFinalize(dest)
    print(state)
}
