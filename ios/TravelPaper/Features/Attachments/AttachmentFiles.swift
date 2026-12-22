import Foundation

/// 一个要传的文件（网页的 `File`）：原样的字节（不重新编码）、名字、按内容认出来的类型。
struct LocalFile: Equatable, Sendable {
    let data: Data
    let name: String
    /// 按内容认出来的类型（`FileChecks.sniff`）；认不出来是 nil（传不了）。
    let mime: String?

    init(data: Data, name: String, mime: String? = nil) {
        self.data = data
        self.name = name
        self.mime = mime ?? FileChecks.sniff(data)
    }

    var isImage: Bool { mime?.hasPrefix("image/") == true }
}

/// 传之前先查（网页 features/attachments/fileChecks.ts）：服务端收 JPEG、PNG、静态 GIF、WebP 和 PDF，一份 20 MB 以内
/// （契约 uploadAttachment：按内容识别类型）。传不了的不离开手机，说一句为什么。
enum FileChecks {
    static let maxBytes = 20 * 1024 * 1024
    static let allowed = ["image/jpeg", "image/png", "image/webp", "image/gif", "application/pdf"]

    /// 传不了的原因（中文），能传是 nil。`imagesOnly`：配图只要图片。
    static func check(_ file: LocalFile, imagesOnly: Bool = false) -> String? {
        let t = Copy.attachments.check.self
        guard let mime = file.mime, allowed.contains(mime), !(imagesOnly && !file.isImage) else { return t.type(file.name) }
        if file.data.count > maxBytes { return t.size(file.name) }
        if file.data.isEmpty { return t.empty(file.name) }
        return nil
    }

    /// 按开头的几个字节认类型（服务端也是按内容认）。空文件当作它的扩展名说的类型，好说「是空文件」。
    static func sniff(_ data: Data) -> String? {
        let b = [UInt8](data.prefix(12))
        func starts(_ p: [UInt8], at offset: Int = 0) -> Bool {
            b.count >= offset + p.count && Array(b[offset..<offset + p.count]) == p
        }
        if starts([0xFF, 0xD8, 0xFF]) { return "image/jpeg" }
        if starts([0x89, 0x50, 0x4E, 0x47]) { return "image/png" }
        if starts([0x47, 0x49, 0x46, 0x38]) { return "image/gif" }
        if starts([0x52, 0x49, 0x46, 0x46]) && starts([0x57, 0x45, 0x42, 0x50], at: 8) { return "image/webp" }
        if starts([0x25, 0x50, 0x44, 0x46]) { return "application/pdf" }
        return nil
    }

    /// 空文件按扩展名给一个类型（否则会先被说成「不是图片或 PDF」）。
    static func declared(_ name: String) -> String? {
        switch (name as NSString).pathExtension.lowercased() {
        case "jpg", "jpeg": "image/jpeg"
        case "png": "image/png"
        case "gif": "image/gif"
        case "webp": "image/webp"
        case "pdf": "application/pdf"
        default: nil
        }
    }

    /// 从「文件」里选的：读出字节；空文件按扩展名认类型。
    static func local(data: Data, name: String) -> LocalFile {
        LocalFile(data: data, name: name, mime: data.isEmpty ? declared(name) : nil)
    }
}
