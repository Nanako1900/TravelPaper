import ImageIO
import PhotosUI
import SwiftUI
import UniformTypeIdentifiers

/// 「从相册选」：系统的照片选择器（`PHPickerViewController`，设计文档 §7）。可以多选，只要图片；
/// 取的是相册里现在的那一份原始表示（`.current`：HEIC 还是 HEIC，不让系统转成 JPEG）。
/// 选择器在 App 之外运行，不需要读整个相册的权限。
struct AlbumPhotoPicker: UIViewControllerRepresentable {
    let done: ([NSItemProvider]) -> Void

    func makeUIViewController(context: Context) -> PHPickerViewController {
        var config = PHPickerConfiguration(photoLibrary: .shared())
        config.filter = .images
        config.selectionLimit = 0
        config.selection = .ordered
        config.preferredAssetRepresentationMode = .current
        let picker = PHPickerViewController(configuration: config)
        picker.delegate = context.coordinator
        return picker
    }

    func updateUIViewController(_ controller: PHPickerViewController, context: Context) {}

    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    @MainActor final class Coordinator: NSObject, PHPickerViewControllerDelegate {
        let done: ([NSItemProvider]) -> Void
        init(done: @escaping ([NSItemProvider]) -> Void) { self.done = done }

        func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
            done(results.map(\.itemProvider))
        }
    }
}

/// 「拍照」：系统相机（只在有相机的设备上；模拟器上「拍照」打开相册）。拍下的没有「原文件」，
/// 照相机给的图和拍摄信息原样写成一个 JPEG。只在真机上验过才算数（DEVICE-CHECKLIST.md）。
struct AlbumCamera: UIViewControllerRepresentable {
    let done: (UIImage?, [String: Any]?) -> Void

    func makeUIViewController(context: Context) -> UIImagePickerController {
        let picker = UIImagePickerController()
        picker.sourceType = .camera
        picker.delegate = context.coordinator
        return picker
    }

    func updateUIViewController(_ controller: UIImagePickerController, context: Context) {}

    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    @MainActor final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
        let done: (UIImage?, [String: Any]?) -> Void
        init(done: @escaping (UIImage?, [String: Any]?) -> Void) { self.done = done }

        func imagePickerController(_ picker: UIImagePickerController,
                                   didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
            done(info[.originalImage] as? UIImage, info[.mediaMetadata] as? [String: Any])
        }

        func imagePickerControllerDidCancel(_ picker: UIImagePickerController) { done(nil, nil) }
    }

    static var available: Bool { UIImagePickerController.isSourceTypeAvailable(.camera) }
}

/// 选好的照片复制进队列自己的文件夹（`UploadStore`）。相册给的文件在回调返回后就删掉，所以在回调里复制。
/// 字节原样复制，不解码、不转码。
enum PickedImport {
    /// 一个一个取（按选的次序）；取不到的跳过。
    @MainActor
    static func load(_ providers: [NSItemProvider], store: UploadStore) async -> [PickedFile] {
        var out: [PickedFile] = []
        for provider in providers {
            guard let type = originalType(provider) else { continue }
            let folderPath = store.newFolder()
            let folder = store.url(folderPath)
            let suggested = provider.suggestedName
            let copied: (name: String, size: Int)? = await withCheckedContinuation { continuation in
                _ = provider.loadFileRepresentation(forTypeIdentifier: type.identifier) { url, _ in
                    continuation.resume(returning: url.flatMap { copy($0, into: folder, suggested: suggested, type: type) })
                }
            }
            guard let copied else {
                store.removeFile(folderPath)
                continue
            }
            out.append(PickedFile(file: "\(folderPath)/\(copied.name)", name: copied.name, size: copied.size,
                                  mime: type.preferredMIMEType,
                                  livePhoto: provider.hasItemConformingToTypeIdentifier(UTType.livePhoto.identifier)))
        }
        return out
    }

    /// 原始表示：选择器列出的第一个图片类型（HEIC、JPEG、DNG…；实况照片只取静态图，视频部分后端不收）。
    static func originalType(_ provider: NSItemProvider) -> UTType? {
        provider.registeredTypeIdentifiers.compactMap(UTType.init).first { $0.conforms(to: .image) }
    }

    /// 在相册的回调里（别的线程）：把文件复制成 `<文件夹>/<原文件名>`。
    nonisolated static func copy(_ url: URL, into folder: URL, suggested: String?, type: UTType)
        -> (name: String, size: Int)? {
        let name = fileName(suggested: suggested, fileURL: url, type: type)
        let target = folder.appending(path: name)
        do {
            try FileManager.default.copyItem(at: url, to: target)
            try FileManager.default.setAttributes([.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication],
                                                  ofItemAtPath: target.path)
            let size = try target.resourceValues(forKeys: [.fileSizeKey]).fileSize ?? 0
            return size > 0 ? (name, size) : nil
        } catch {
            return nil
        }
    }

    /// 原文件名（`IMG_0001.HEIC`）：选择器给的名字没有扩展名时加上类型的扩展名。去掉契约不收的字符（路径分隔、控制、格式字符）。
    nonisolated static func fileName(suggested: String?, fileURL: URL?, type: UTType) -> String {
        let fromFile = fileURL?.lastPathComponent
        let ext = type.preferredFilenameExtension ?? "jpg"
        var name: String
        if let suggested, !suggested.isEmpty {
            name = suggested
            if (name as NSString).pathExtension.isEmpty {
                // 文件自己的扩展名（大小写照原样），否则类型的。
                let fileExt = fromFile.map { ($0 as NSString).pathExtension } ?? ""
                name += "." + (fileExt.isEmpty ? ext : fileExt)
            }
        } else {
            name = fromFile ?? "photo.\(ext)"
        }
        return safeName(name, ext: ext)
    }

    nonisolated static func safeName(_ raw: String, ext: String) -> String {
        let cleaned = String(String.UnicodeScalarView(raw.unicodeScalars.filter { s in
            s != "/" && s != "\\" && !(s.value < 0x20) && !(0x7f...0x9f).contains(s.value)
                && s.properties.generalCategory != .format
        })).trimmingCharacters(in: .whitespaces)
        let name = cleaned == "." || cleaned == ".." || cleaned.isEmpty ? "photo.\(ext)" : cleaned
        return name.count > 255 ? String(name.suffix(255)) : name
    }

    /// 相机拍下的：照相机给的图和拍摄信息写成一个 JPEG（`IMG_年月日_时分秒.jpg`）。
    @MainActor
    static func camera(_ image: UIImage, metadata: [String: Any]?, store: UploadStore, now: Date) -> PickedFile? {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyyMMdd_HHmmss"
        let name = "IMG_\(formatter.string(from: now)).jpg"
        let path = store.newFilePath(name: name)
        guard let data = jpeg(image, metadata: metadata),
              (try? data.write(to: store.url(path), options: [.completeFileProtectionUntilFirstUserAuthentication]))
                != nil else {
            store.removeFile(path)
            return nil
        }
        return PickedFile(file: path, name: name, size: data.count, mime: "image/jpeg")
    }

    /// 照相机给的图和拍摄信息写成 JPEG 的字节（拍下的没有「原文件」）。
    static func jpeg(_ image: UIImage, metadata: [String: Any]?) -> Data? {
        guard let cg = image.cgImage else { return nil }
        let data = NSMutableData()
        guard let dest = CGImageDestinationCreateWithData(data, UTType.jpeg.identifier as CFString, 1, nil) else { return nil }
        var props = metadata ?? [:]
        props[kCGImageDestinationLossyCompressionQuality as String] = 0.92
        props[kCGImagePropertyOrientation as String] = Int32(CGImagePropertyOrientation(image.imageOrientation).rawValue)
        CGImageDestinationAddImage(dest, cg, props as CFDictionary)
        return CGImageDestinationFinalize(dest) ? data as Data : nil
    }
}

extension CGImagePropertyOrientation {
    init(_ o: UIImage.Orientation) {
        switch o {
        case .up: self = .up
        case .down: self = .down
        case .left: self = .left
        case .right: self = .right
        case .upMirrored: self = .upMirrored
        case .downMirrored: self = .downMirrored
        case .leftMirrored: self = .leftMirrored
        case .rightMirrored: self = .rightMirrored
        @unknown default: self = .up
        }
    }
}
