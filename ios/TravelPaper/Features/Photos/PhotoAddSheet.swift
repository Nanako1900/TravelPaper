import SwiftUI

/// 加一张配图（网页 features/photos/PhotoSheet，reference/editing/cover-sheet--default）：图片和它是哪一类。自己拍的
/// 不用再填；网上的照片和 AI 生成的要写来源和来源的 https 地址，只给同行人看，不会出现在分享链接和导出里。
/// 加上后收起并「配图已加上 · 撤回」；没加上写在最上面，选的图和填的都留着。
struct PhotoAddSheet: View {
    let title: String
    let target: PhotoTarget
    /// 住处或景点：AI 生成的图不能当作它。
    let isPlace: Bool
    let close: () -> Void
    @Environment(AppEnvironment.self) private var env
    @Environment(BookStore.self) private var bookStore
    @Environment(\.sheetTurn) private var turn
    @State private var file: LocalFile?
    @State private var fileError: String?
    @State private var values = PhotoForm.Values()
    @State private var errors: [PhotoForm.Field: String] = [:]
    @State private var submitted = false
    @State private var busy = false
    @State private var failure: String?
    /// 这一张图、这样填的幂等键：没加上再点「加上」用同一个，换了图或改了来源换一个新的（同一个键配不同的请求会被拒绝）。
    @State private var key = APIClient.idempotencyKey()

    var body: some View {
        let t = Copy.photos.sheet.self
        SheetContainer(title: title) {
            if let failure {
                Text(failure).tpFont(.secondary).foregroundStyle(.tp(.payable)).accessibilityIdentifier("photo.error")
            }
            ImagePickField(label: t.file, hint: t.fileHint, error: fileError, file: file,
                           pickFailed: { fileError = Copy.ios.uploads.pickFailed(1) }) { picked in
                file = picked
                fileError = FileChecks.check(picked, imagesOnly: true)
            }
            originChoices
            if PhotoForm.needsSource(values.origin) {
                TPField(label: t.sourceName, error: errors[.sourceName], hint: PhotoForm.nameHint(values.origin)) {
                    TextField("", text: $values.sourceName).autocorrectionDisabled().accessibilityIdentifier("photo.sourceName")
                }
                TPField(label: t.sourceUrl, error: errors[.sourceURL], hint: t.sourceUrlHint) {
                    TextField("", text: $values.sourceURL)
                        .keyboardType(.URL).textInputAutocapitalization(.never).autocorrectionDisabled()
                        .accessibilityIdentifier("photo.sourceURL")
                }
            }
            if values.origin == .external { Text(t.externalNote).tpFont(.label).foregroundStyle(.tp(.ink3)) }
            if values.origin == .aiGenerated { Text(t.aiNote).tpFont(.label).foregroundStyle(.tp(.ink3)) }
        } footer: {
            EditorFooter(error: nil) {
                Button { Task { await save() } } label: {
                    HStack(spacing: 6) {
                        if busy { ProgressView().tint(.tp(.white)) }
                        Text(t.save)
                    }
                }
                .buttonStyle(.tp(.primary, fullWidth: true))
                .disabled(busy)
                .accessibilityIdentifier("photo.save")
            }
        }
        .presentationDetents([.medium, .large])
        .interactiveDismissDisabled(busy)
        .onChange(of: values) {
            key = APIClient.idempotencyKey()
            if submitted { errors = PhotoForm.validate(values, isPlace: isPlace) }
        }
        .onChange(of: file) { key = APIClient.idempotencyKey() }
    }

    /// 这张图是：自己拍的、网上的照片、AI 生成（单选）。
    private var originChoices: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(Copy.photos.sheet.origin).tpFont(.secondary, .medium).foregroundStyle(.tp(.ink2))
                .accessibilityAddTraits(.isHeader)
            AdaptiveStack(spacing: 8) {
                ForEach(PhotoForm.origins, id: \.self) { origin in
                    ChoiceChip(title: PhotoForm.title(origin), selected: values.origin == origin, weight: .regular,
                               radio: true) { values.origin = origin }
                        .accessibilityIdentifier("photo.origin.\(origin.rawValue)")
                }
            }
            if let e = errors[.origin] { Text(e).tpFont(.secondary).foregroundStyle(.tp(.payable)) }
        }
    }

    private func save() async {
        // 连点两下：第二下不发（按钮要等下一帧才变灰）。
        guard !busy else { return }
        submitted = true
        failure = nil
        errors = PhotoForm.validate(values, isPlace: isPlace)
        guard let file else {
            fileError = Copy.photos.sheet.fileRequired
            Haptics.warning()
            return
        }
        guard errors.isEmpty, fileError == nil else {
            Haptics.warning()
            return
        }
        guard let api = env.api else {
            failure = ErrorText.text(for: APIError.network, offline: true)
            return
        }
        busy = true
        defer { busy = false }
        do {
            let (_, cs) = try await AttachmentAPI.addPhoto(api: api, bookID: bookStore.bookID, file: file, target: target,
                                                           credit: PhotoForm.credit(values), key: key)
            Haptics.success()
            let book = bookStore
            env.toasts.show(Copy.photos.toast.added, undo: ChangeSets.undoAction(cs, bookID: book.bookID, env: env) {
                await book.refreshAfterAttachments()
            })
            close()
            await book.refreshAfterAttachments()
        } catch {
            turn.tell(AttachmentAPI.photoFailureText(error, offline: !env.network.isOnline), env: env) { failure = $0 }
        }
    }
}

/// 「图片」：选一张图（拍一张、从相册选、从「文件」选）；选好了显示小图、名字和「换一张」。
struct ImagePickField: View {
    let label: String
    let hint: String
    let error: String?
    let file: LocalFile?
    /// 选的那张没取出来。
    let pickFailed: () -> Void
    let pick: (LocalFile) -> Void
    @State private var choosing = false
    @State private var camera = false
    @State private var library = false
    @State private var files = false

    var body: some View {
        TPField(label: label, error: error, hint: hint) {
            Button { choose() } label: {
                HStack(spacing: 10) {
                    if let file, let image = UIImage(data: file.data) {
                        Image(uiImage: image).resizable().scaledToFill()
                            .frame(width: 32, height: 32)
                            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                            .accessibilityHidden(true)
                    }
                    Text(file.map { Copy.ios.photos.picked($0.name) } ?? Copy.ios.photos.pick)
                        .foregroundStyle(.tp(file == nil ? .ink3 : .ink)).lineLimit(1).truncationMode(.middle)
                    Spacer(minLength: 0)
                    if file != nil { Text(Copy.ios.photos.repick).tpFont(.control, .semibold).foregroundStyle(.tp(.accent)) }
                }
                .frame(maxWidth: .infinity, minHeight: TPSpace.target, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("photo.file")
        }
        .confirmationDialog(label, isPresented: $choosing, titleVisibility: .hidden) {
            if AlbumCamera.available { Button(Copy.attachments.takePhoto) { camera = true } }
            Button(Copy.album.upload.fromLibrary) { library = true }
            Button(Copy.ios.attachments.fromFiles) { files = true }
        }
        .fullScreenCover(isPresented: $camera) {
            AlbumCamera { image, metadata in
                camera = false
                if let image { take(CameraFile.picked(image, metadata: metadata, now: Date())) }
            }
            .ignoresSafeArea()
        }
        .sheet(isPresented: $library) {
            AttachmentPhotoPicker(single: true) { providers in
                library = false
                Task { take(await AttachmentPhotoPicker.load(providers)) }
            }
            .ignoresSafeArea()
        }
        .fileImporter(isPresented: $files, allowedContentTypes: FilePickers.fileTypes(imagesOnly: true)) { result in
            if case .success(let url) = result {
                take(FilePickers.read(url).map { PickedFiles(files: [$0]) } ?? PickedFiles(failed: 1))
            }
        }
    }

    private func take(_ picked: PickedFiles) {
        if let f = picked.files.first { pick(f) } else if picked.failed > 0 { pickFailed() }
    }

    private func choose() {
        #if DEBUG
        // 界面测试 `TP_PICKER_SAMPLES`：直接交出画出来的第一张图（见 SamplePhotos）。
        if let spec = ProcessInfo.processInfo.environment["TP_PICKER_SAMPLES"],
           let sample = SamplePhotos.files(spec: spec).first {
            pick(LocalFile(data: sample.data, name: sample.name))
            return
        }
        #endif
        choosing = true
    }
}
