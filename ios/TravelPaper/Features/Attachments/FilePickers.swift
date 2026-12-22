import PhotosUI
import SwiftUI
import UniformTypeIdentifiers

/// 「拍一张」「选文件」（网页 features/attachments/FilePickers）：拍一张打开相机（没有相机的设备打开相册），
/// 选文件问从相册还是从「文件」选（图片或 PDF，可以多选）。选好的原样交出去（`onFiles`），查类型和大小是上传队列的事。
/// `imagesOnly`：只要一张图片（配图），没有「从「文件」选」的 PDF。
struct FilePickers: View {
    var cameraPrimary = false
    var disabled = false
    var imagesOnly = false
    var identifier = "files"
    let onFiles: (PickedFiles) -> Void
    @State private var camera = false
    @State private var library = false
    @State private var files = false
    @State private var choosing = false

    var body: some View {
        let t = Copy.attachments.self
        HStack(spacing: 8) {
            Button(t.takePhoto) { takePhoto() }
                .buttonStyle(.tp(cameraPrimary ? .primary : .secondary))
                .accessibilityIdentifier("\(identifier).camera")
            Button(t.chooseFile) { chooseFile() }
                .buttonStyle(.tp(.secondary))
                .accessibilityIdentifier("\(identifier).choose")
        }
        .disabled(disabled)
        .confirmationDialog(t.chooseFile, isPresented: $choosing, titleVisibility: .hidden) {
            Button(Copy.album.upload.fromLibrary) { library = true }
            Button(Copy.ios.attachments.fromFiles) { files = true }
        }
        .fullScreenCover(isPresented: $camera) {
            AlbumCamera { image, metadata in
                camera = false
                if let image { onFiles(CameraFile.picked(image, metadata: metadata, now: Date())) }
            }
            .ignoresSafeArea()
        }
        .sheet(isPresented: $library) {
            AttachmentPhotoPicker(single: imagesOnly) { providers in
                library = false
                Task { onFiles(await AttachmentPhotoPicker.load(providers)) }
            }
            .ignoresSafeArea()
        }
        .fileImporter(isPresented: $files, allowedContentTypes: Self.fileTypes(imagesOnly: imagesOnly),
                      allowsMultipleSelection: !imagesOnly) { result in
            guard case .success(let urls) = result else { return }
            let read = urls.compactMap(Self.read)
            onFiles(PickedFiles(files: read, failed: urls.count - read.count))
        }
    }

    private func takePhoto() {
        if deliverSamples() { return }
        if AlbumCamera.available { camera = true } else { library = true }
    }

    private func chooseFile() {
        if deliverSamples() { return }
        choosing = true
    }

    /// 界面测试 `TP_PICKER_SAMPLES`：不经过系统的选择器，直接交出画出来的几张图（见 SamplePhotos）。
    private func deliverSamples() -> Bool {
        #if DEBUG
        if let spec = ProcessInfo.processInfo.environment["TP_PICKER_SAMPLES"] {
            onFiles(PickedFiles(files: SamplePhotos.files(spec: spec).map { LocalFile(data: $0.data, name: $0.name) }))
            return true
        }
        #endif
        return false
    }

    static func fileTypes(imagesOnly: Bool) -> [UTType] {
        let images: [UTType] = [.jpeg, .png, .gif, .webP]
        return imagesOnly ? images : images + [.pdf]
    }

    /// 「文件」给的（带安全范围的地址）：读出原样的字节。最多读到比上限多一个字节：几百 MB 的 PDF 不整个读进内存
    /// （会被系统收掉），读到的这一截照样让上传队列说「太大了」。
    static func read(_ url: URL) -> LocalFile? {
        let scoped = url.startAccessingSecurityScopedResource()
        defer { if scoped { url.stopAccessingSecurityScopedResource() } }
        guard let handle = try? FileHandle(forReadingFrom: url) else { return nil }
        defer { try? handle.close() }
        // 空文件读出来是 nil（交给上传队列说「是空文件」）。
        guard let data = try? handle.read(upToCount: FileChecks.maxBytes + 1) ?? Data() else { return nil }
        return FileChecks.local(data: data, name: url.lastPathComponent)
    }
}

/// 拍下的：照相机给的图和拍摄信息写成一个 JPEG（和图册的拍照一样，`PickedImport.jpeg`）。
enum CameraFile {
    /// 拍下的一张；写不成 JPEG 时报一张没取出来。
    @MainActor
    static func picked(_ image: UIImage, metadata: [String: Any]?, now: Date) -> PickedFiles {
        make(image, metadata: metadata, now: now).map { PickedFiles(files: [$0]) } ?? PickedFiles(failed: 1)
    }

    @MainActor
    static func make(_ image: UIImage, metadata: [String: Any]?, now: Date) -> LocalFile? {
        guard let data = PickedImport.jpeg(image, metadata: metadata) else { return nil }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyyMMdd_HHmmss"
        return LocalFile(data: data, name: "IMG_\(formatter.string(from: now)).jpg", mime: "image/jpeg")
    }
}

/// 附件的「从相册选」：系统的照片选择器，要服务端收的格式（`.compatible`：HEIC 由系统交成 JPEG，
/// 和网页在 iPhone 上选图一样；JPEG、PNG 原样）。可以多选；配图只选一张。
struct AttachmentPhotoPicker: UIViewControllerRepresentable {
    var single = false
    let done: ([NSItemProvider]) -> Void

    func makeUIViewController(context: Context) -> PHPickerViewController {
        var config = PHPickerConfiguration()
        config.filter = .images
        config.selectionLimit = single ? 1 : 0
        config.selection = .ordered
        config.preferredAssetRepresentationMode = .compatible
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

    /// 服务端收的几种，按这个次序找。
    static let kept: [UTType] = [.jpeg, .png, .gif, .webP]

    /// 一个一个取出原样的字节（按选的次序）；取不到的数出来，由那一处告诉人。
    static func load(_ providers: [NSItemProvider]) async -> PickedFiles {
        var out: [LocalFile] = []
        for provider in providers {
            let registered = provider.registeredTypeIdentifiers.compactMap(UTType.init)
            let type = kept.first { k in registered.contains { $0.conforms(to: k) } } ?? .jpeg
            let suggested = provider.suggestedName
            let data: Data? = await withCheckedContinuation { continuation in
                _ = provider.loadDataRepresentation(forTypeIdentifier: type.identifier) { data, _ in
                    continuation.resume(returning: data)
                }
            }
            guard let data else { continue }
            let name = PickedImport.fileName(suggested: suggested, fileURL: nil, type: type)
            out.append(LocalFile(data: data, name: name))
        }
        return PickedFiles(files: out, failed: providers.count - out.count)
    }
}
