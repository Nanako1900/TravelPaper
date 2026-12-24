import Foundation
import HTTPTypes
import OpenAPIRuntime

typealias AttachmentTarget = Components.Schemas.AttachmentTarget
typealias PhotoTarget = Components.Schemas.PhotoTarget

/// 附件和配图的写入（网页 api/attachments.ts、api/photos.ts）。都带 X-TP-CSRF；改已有的（归档、删）带看到的版本
/// （If-Match）；新传的带幂等键，可以加进一组改动（X-Change-Set）。返回服务端的新版本和这一组改动的标识。
enum AttachmentAPI {
    /// `POST /books/{id}/attachments`（multipart）：`target` 一个 JSON 部分（没有就进我的待整理），再是文件本身。
    /// 文件那一部分自己拼：生成的代码写 `text/plain`，服务端按这一部分的类型和内容收。
    static func upload(api: APIClient, bookID: String, file: LocalFile, target: AttachmentTarget?,
                       changeSet: String?, key: String) async throws(APIError) -> (Attachment, String?) {
        typealias Part = Operations.UploadAttachment.Input.Body.MultipartFormPayload
        var list: [Part] = []
        if let target { list.append(.target(.init(payload: .init(body: target)))) }
        list.append(filePart(file))
        let parts = list
        return try await api.call {
            let created = try await $0.uploadAttachment(
                path: .init(bookId: bookID),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, xChangeSet: changeSet, idempotencyKey: key),
                body: .multipartForm(MultipartBody(parts))).created
            return (try created.body.json, created.headers.xChangeSet)
        }
    }

    /// `POST …/attachments/{id}/file`：把待整理里的一张归到一笔账、一项预订或一项日程上（If-Match）。
    static func file(api: APIClient, bookID: String, attachment: Attachment, target: AttachmentTarget,
                     changeSet: String?) async throws(APIError) -> (Attachment, String?) {
        try await api.call {
            let ok = try await $0.fileAttachment(
                path: .init(bookId: bookID, attachmentId: attachment.id),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(attachment.version),
                               xChangeSet: changeSet, idempotencyKey: APIClient.idempotencyKey()),
                body: .json(.init(target: target))).ok
            return (try ok.body.json, ok.headers.xChangeSet)
        }
    }

    /// `DELETE …/attachments/{id}`（If-Match）：进回收站，可以撤回。
    static func delete(api: APIClient, bookID: String, attachment: Attachment) async throws(APIError) -> String? {
        try await api.call {
            try await $0.deleteAttachment(
                path: .init(bookId: bookID, attachmentId: attachment.id),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: APIClient.ifMatch(attachment.version)))
                .noContent.headers.xChangeSet
        }
    }

    /// `POST /books/{id}/photos`（multipart）：`target`、`photo` 两个 JSON 部分，再是图片。不带 If-Match：加一张配图
    /// 不改目标本身，只是加进它的 `photo_ids`（最早的一张还是主图，直到有人选别的）。`key`：同一张图、同样的来源
    /// 再点一次「加上」时用同一个（`PhotoAddSheet`），服务端收到过就取回第一次的结果，不会多出一张。
    static func addPhoto(api: APIClient, bookID: String, file: LocalFile, target: PhotoTarget,
                         credit: Components.Schemas.PhotoSourceInput, key: String) async throws(APIError) -> (Attachment, String?) {
        typealias Part = Operations.AddPhoto.Input.Body.MultipartFormPayload
        var headers = HTTPFields()
        headers[.contentType] = file.mime ?? "application/octet-stream"
        let parts: [Part] = [
            .target(.init(payload: .init(body: target))),
            .photo(.init(payload: .init(body: credit))),
            .undocumented(MultipartRawPart(name: "file", filename: file.name, headerFields: headers, body: HTTPBody(file.data))),
        ]
        return try await api.call {
            let created = try await $0.addPhoto(
                path: .init(bookId: bookID),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: key),
                body: .multipartForm(MultipartBody(parts))).created
            return (try created.body.json, created.headers.xChangeSet)
        }
    }

    /// 选主图：改目标自己（书 `cover_photo_id`、某一天 `photo_id`、日程项 `cover_photo_id`），带看到的版本。
    /// nil 回到默认（最早的一张）。返回这一组改动的标识。
    static func setPrimary(api: APIClient, bookID: String, target: PhotoTarget, version: Int,
                           photoID: String?) async throws(APIError) -> String? {
        let csrf = APIClient.csrfFromSession, ifMatch = APIClient.ifMatch(version)
        let field = target._type == .day ? "photo_id" : "cover_photo_id"
        let data = JSONValue.data([field: photoID.map(JSONValue.string) ?? .null])
        do {
            return try await MergePatchBodyMiddleware.$body.withValue(data) { () async throws -> String? in
                try await patch(api: api, bookID: bookID, target: target, csrf: csrf, ifMatch: ifMatch)
            }
        } catch {
            throw error.asAPIError
        }
    }

    private static func patch(api: APIClient, bookID: String, target: PhotoTarget, csrf: String,
                              ifMatch: String) async throws(APIError) -> String? {
        switch target._type {
        case .book:
            return try await api.call {
                try await $0.patchBook(path: .init(bookId: bookID), headers: .init(xTpCsrf: csrf, ifMatch: ifMatch),
                                       body: .json(.init())).ok.headers.xChangeSet
            }
        case .day:
            return try await api.call {
                try await $0.patchDay(path: .init(bookId: bookID, date: target.id),
                                      headers: .init(xTpCsrf: csrf, ifMatch: ifMatch), body: .json(.init()))
                    .ok.headers.xChangeSet
            }
        case .item, .candidate:
            return try await api.call {
                try await $0.patchItem(path: .init(bookId: bookID, itemId: target.id),
                                       headers: .init(xTpCsrf: csrf, ifMatch: ifMatch), body: .json(.init()))
                    .ok.headers.xChangeSet
            }
        case .unknownValue:
            throw APIError(status: 0, code: .unknown, message: "unknown photo target")
        }
    }

    private static func filePart(_ file: LocalFile) -> Operations.UploadAttachment.Input.Body.MultipartFormPayload {
        var headers = HTTPFields()
        headers[.contentType] = file.mime ?? "application/octet-stream"
        return .undocumented(MultipartRawPart(name: "file", filename: file.name, headerFields: headers,
                                              body: HTTPBody(file.data)))
    }

    // MARK: - 说给人听

    /// 传不上去的原因（网页 useUploads 的 failureText）：规则按名字说，服务端收不了的文件，其余照常。
    static func failureText(_ error: APIError, offline: Bool) -> String {
        let u = Copy.attachments.upload.self
        if error.code == .ruleViolation, let rule = error.rule, let text = LIfPresent("attachments.upload.rule.\(rule)") {
            return text
        }
        if error.code == .invalidRequest, error.fields.contains(where: { $0 == "file" || $0 == "mime" }) {
            return u.invalidFile
        }
        return ErrorText.text(for: error, offline: offline)
    }

    /// 配图没加上的原因（网页 PhotoSlot 的 photoErrorText）。
    static func photoFailureText(_ error: APIError, offline: Bool) -> String {
        if error.code == .ruleViolation, let rule = error.rule, let text = LIfPresent("photos.rule.\(rule)") {
            return text
        }
        if error.fields.contains("photo") { return Copy.photos.creditRefused }
        if error.fields.contains(where: { $0 == "file" || $0 == "mime" }) { return Copy.attachments.upload.invalidFile }
        return ErrorText.text(for: error, offline: offline)
    }
}

extension ChangeSets {
    /// 撤回提示里的「撤回」：整组撤回，说撤回了什么，再让 `after` 重新读受影响的东西。没有改动组时没有「撤回」。
    @MainActor
    static func undoAction(_ changeSetID: String?, bookID: String, env: AppEnvironment,
                           after: @escaping @MainActor () async -> Void) -> (@MainActor () async -> Void)? {
        guard let changeSetID, let api = env.api else { return nil }
        let outbox = env.outbox, owner = outbox.owner()
        return {
            // 只替当时写的那个人撤回：换了人登录的不发，途中换了的不拿结果给新的人看。
            guard outbox.owner() == owner else { return }
            let sent = await SendAs.me(outbox) { () async -> String in
                do {
                    return try await revert(changeSetID, bookID: bookID, api: api)
                } catch {
                    return ErrorText.text(for: error, offline: !env.network.isOnline)
                }
            }
            guard sent.stillMe else { return }
            env.toasts.show(sent.result)
            await after()
        }
    }
}
