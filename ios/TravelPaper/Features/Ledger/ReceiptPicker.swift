import PhotosUI
import SwiftUI
import UniformTypeIdentifiers

/// 拍小票（网页 sheet/ReceiptPicker.tsx）：新记一笔时放在说明右边。拍照（有相机时）或者从相册选；
/// 选好的图先等在这里（缩略图，点它重拍），记下之后马上传到这笔账上，和账在同一组改动里（一次撤回两样一起撤）。
/// 没网时跟着账存在手机上（不超过 10 MB）。传之前先查类型和大小，不行时说一句（`problem`）。
struct ReceiptPicker: View {
    @Binding var file: ReceiptFile?
    @Binding var problem: String?
    @State private var showCamera = false
    @State private var showLibrary = false
    @State private var picked: PhotosPickerItem?

    /// 服务端收的（契约 uploadAttachment）：JPEG、PNG、WebP、GIF，一张 20 MB 以内。别的（HEIC）转成 JPEG。
    static let maxBytes = 20 * 1024 * 1024
    static let kept: [UTType: String] = [.jpeg: "image/jpeg", .png: "image/png", .webP: "image/webp", .gif: "image/gif"]

    var body: some View {
        let q = Copy.ledger.sheet.quick.self
        Group {
            if let file {
                HStack(spacing: 0) {
                    picker {
                        Group {
                            if let image = UIImage(data: file.data) {
                                Image(uiImage: image).resizable().scaledToFill()
                            } else {
                                Text(q.receiptShort).tpFont(.label).foregroundStyle(.tp(.ink2))
                            }
                        }
                        .frame(width: TPSpace.target, height: TPSpace.target)
                        .background(Color.tp(.muted))
                        .clipShape(RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                        .overlay {
                            RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                                .strokeBorder(Color.tp(.lineStrong), lineWidth: 1)
                        }
                    }
                    .accessibilityLabel(q.receiptRetake)
                    .accessibilityValue(q.receiptPicked(file.name))
                    Button {
                        self.file = nil
                    } label: {
                        Image(systemName: "xmark").font(.system(size: 13, weight: .semibold)).foregroundStyle(.tp(.ink3))
                            .frame(width: 36, height: TPSpace.target).contentShape(Rectangle())
                    }
                    .accessibilityLabel(q.receiptRemove)
                }
            } else {
                picker {
                    Text(q.receipt).tpFont(.control, .semibold).foregroundStyle(.tp(.ink))
                        .padding(.horizontal, 14)
                        .frame(minHeight: TPSpace.target)
                        .background(Color.tp(.surface), in: RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous))
                        .overlay {
                            RoundedRectangle(cornerRadius: TPRadius.control, style: .continuous)
                                .strokeBorder(Color.tp(.lineStrong), lineWidth: 1)
                        }
                }
                .accessibilityLabel(q.receipt)
            }
        }
        .fixedSize()
        .accessibilityIdentifier("expense.receipt")
        .photosPicker(isPresented: $showLibrary, selection: $picked, matching: .images, preferredItemEncoding: .current)
        .onChange(of: picked) { _, item in
            guard let item else { return }
            picked = nil
            Task { await load(item) }
        }
        .fullScreenCover(isPresented: $showCamera) {
            CameraPicker { image in
                showCamera = false
                if let image { take(image.jpegData(compressionQuality: 0.85), type: "image/jpeg") }
            }
            .ignoresSafeArea()
        }
    }

    /// 有相机时一个小菜单（拍照、从相册选）；模拟器之类没有相机时直接打开相册。
    @ViewBuilder private func picker<Label: View>(@ViewBuilder label: () -> Label) -> some View {
        if UIImagePickerController.isSourceTypeAvailable(.camera) {
            Menu {
                Button(Copy.album.upload.camera, systemImage: "camera") { showCamera = true }
                Button(Copy.album.upload.fromLibrary, systemImage: "photo.on.rectangle") { showLibrary = true }
            } label: { label() }
        } else {
            Button { showLibrary = true } label: { label() }.buttonStyle(.plain)
        }
    }

    private func load(_ item: PhotosPickerItem) async {
        guard let data = try? await item.loadTransferable(type: Data.self) else { return }
        let type = item.supportedContentTypes.first
        if let type, let mime = Self.kept.first(where: { type.conforms(to: $0.key) })?.value {
            take(data, type: mime)
        } else {
            // HEIC 之类服务端不收的：转成 JPEG（小票不需要原图）。
            take(UIImage(data: data)?.jpegData(compressionQuality: 0.85), type: "image/jpeg")
        }
    }

    private func take(_ data: Data?, type: String) {
        let ext = type == "image/png" ? "png" : type == "image/webp" ? "webp" : type == "image/gif" ? "gif" : "jpg"
        let name = "receipt.\(ext)"
        guard let data, !data.isEmpty else {
            problem = Copy.attachments.check.empty(name)
            return
        }
        guard data.count <= Self.maxBytes else {
            problem = Copy.attachments.check.size(name)
            return
        }
        problem = nil
        file = ReceiptFile(data: data, name: name, type: type)
    }
}

/// 系统相机（UIImagePickerController）：拍一张就回来，取消时是 nil。
private struct CameraPicker: UIViewControllerRepresentable {
    let done: (UIImage?) -> Void

    func makeUIViewController(context: Context) -> UIImagePickerController {
        let picker = UIImagePickerController()
        picker.sourceType = .camera
        picker.delegate = context.coordinator
        return picker
    }

    func updateUIViewController(_ controller: UIImagePickerController, context: Context) {}

    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    @MainActor final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
        let done: (UIImage?) -> Void
        init(done: @escaping (UIImage?) -> Void) { self.done = done }

        func imagePickerController(_ picker: UIImagePickerController,
                                   didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
            done(info[.originalImage] as? UIImage)
        }

        func imagePickerControllerDidCancel(_ picker: UIImagePickerController) { done(nil) }
    }
}
