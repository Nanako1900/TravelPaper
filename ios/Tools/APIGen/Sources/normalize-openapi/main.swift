// 把 docs/contract/openapi.yaml 改写成 swift-openapi-generator 1.x 能完整生成的样子。
//
// 生成器不认识 OpenAPI 3.1 的可空写法（`anyOf: [X, {type: 'null'}]`、`type: [string, 'null']`），
// 遇到时会整个跳过这个属性，生成的类型就少了字段。这里做的改写只有这几种，都不改变字段的含义：
//
// 1. 可空：去掉 `null` 这一支，属性本身保留；它若在 `required` 里，就从 `required` 去掉，
//    这样生成的是可选类型，`null` 和缺省都解成 `nil`。
//    某个变体里固定为 `null` 的属性（`{type: 'null'}`）改成不限类型的可选属性。
// 2. 去掉生成器不支持、也不影响类型形状的校验关键字：`if`/`then`/`else`、`not`、
//    `dependentRequired`、`unevaluatedProperties`。这些规则由服务端校验。
// 3. 去掉 `additionalProperties: false`。客户端按宽松读取：后端新增字段时，已经装在手机上的
//    App 不会因为多了一个键而解码失败。
//
// 5. 响应头一律当作可选（header 对象上的 `required: true` 去掉）。缺了某个响应头不该让整个响应解码失败。
// 4. 指向别的 schema 某个属性的引用（`$ref: '#/components/schemas/A/properties/b'`）就地展开。
//    生成器只认整个 schema 的引用，否则会把它当成不限类型。
//
// 输出保持原来的键顺序，同样的输入每次得到同样的输出。
import Foundation
import Yams

let droppedKeywords: Set<String> = ["if", "then", "else", "not", "dependentRequired", "unevaluatedProperties"]

func isFalse(_ node: Node) -> Bool { node.bool == false }

/// 解析 `#/a/b/c` 形式的 JSON 指针，只用于属性级引用。
func resolvePointer(_ ref: String, in root: Node) -> Node? {
    guard ref.hasPrefix("#/") else { return nil }
    var node = root
    for part in ref.dropFirst(2).split(separator: "/") {
        let key = part.replacingOccurrences(of: "~1", with: "/").replacingOccurrences(of: "~0", with: "~")
        guard let next = node.mapping?[key] else { return nil }
        node = next
    }
    return node
}

func isPropertyRef(_ ref: String) -> Bool {
    ref.hasPrefix("#/components/schemas/") && ref.contains("/properties/")
}

func isNullSchema(_ node: Node) -> Bool {
    guard let map = node.mapping, let type = map["type"] else { return false }
    return type.string == "null" && map.count == 1
}

/// 规范化一个 schema 节点。返回改写后的节点，以及它原本是否允许 null。
func normalizeSchema(_ node: Node, root: Node) -> (Node, Bool) {
    switch node {
    case .sequence(let seq):
        return (.sequence(Node.Sequence(seq.map { normalizeSchema($0, root: root).0 }, seq.tag, seq.style)), false)
    case .mapping(let map):
        return normalizeMapping(map, root: root)
    default:
        return (node, false)
    }
}

func normalizeMapping(_ map: Node.Mapping, root: Node) -> (Node, Bool) {
    var nullable = false
    var pairs: [(Node, Node)] = []
    var merged: [(Node, Node)]?

    for (keyNode, value) in map {
        guard let key = keyNode.string else { pairs.append((keyNode, value)); continue }
        if droppedKeywords.contains(key) { continue }
        if key == "additionalProperties", isFalse(value) { continue }
        // header 对象：有 schema、没有 in。参数（有 in）的 required 保持不变。
        if key == "required", value.bool == true, map["schema"] != nil, map["in"] == nil { continue }
        if key == "$ref", let ref = value.string, isPropertyRef(ref), let target = resolvePointer(ref, in: root) {
            let (inlined, targetNullable) = normalizeSchema(target, root: root)
            if targetNullable { nullable = true }
            if case .mapping(let inner) = inlined { merged = (merged ?? []) + Array(inner) }
            continue
        }
        switch key {
        case "type":
            if value.string == "null" {
                nullable = true
            } else if case .sequence(let types) = value {
                let rest = types.filter { $0.string != "null" }
                if rest.count != types.count { nullable = true }
                pairs.append((keyNode, rest.count == 1 ? rest[0] : .sequence(Node.Sequence(rest))))
            } else {
                pairs.append((keyNode, value))
            }
        case "enum":
            if case .sequence(let values) = value {
                let rest = values.filter { !($0.scalar?.string == "null" && $0.scalar?.style == .plain) && $0.string != "~" }
                if rest.count != values.count { nullable = true }
                pairs.append((keyNode, .sequence(Node.Sequence(rest))))
            } else {
                pairs.append((keyNode, value))
            }
        case "anyOf", "oneOf":
            guard case .sequence(let options) = value else { pairs.append((keyNode, value)); continue }
            let rest = options.filter { !isNullSchema($0) }
            if rest.count != options.count { nullable = true }
            if rest.count == 1, case .mapping(let only) = normalizeSchema(rest[0], root: root).0 {
                merged = (merged ?? []) + Array(only)
            } else {
                pairs.append((keyNode, .sequence(Node.Sequence(rest.map { normalizeSchema($0, root: root).0 }))))
            }
        case "properties":
            pairs.append((keyNode, value))
        default:
            pairs.append((keyNode, normalizeSchema(value, root: root).0))
        }
    }

    if let merged {
        // 只剩一支时，把它的内容并进来；外层已有的键（readOnly、description 等）优先。
        let existing = Set(pairs.compactMap { $0.0.string })
        pairs.append(contentsOf: merged.filter { !existing.contains($0.0.string ?? "") })
    }

    // 属性：逐个规范化，可空的从 required 里去掉。
    var nullableProps: Set<String> = []
    pairs = pairs.map { pair in
        guard pair.0.string == "properties", case .mapping(let props) = pair.1 else { return pair }
        let rebuilt = props.map { (nameNode, schema) -> (Node, Node) in
            let (normalized, isNullable) = normalizeSchema(schema, root: root)
            if isNullable, let name = nameNode.string { nullableProps.insert(name) }
            return (nameNode, normalized)
        }
        return (pair.0, .mapping(Node.Mapping(rebuilt, props.tag, props.style)))
    }
    if !nullableProps.isEmpty {
        pairs = pairs.compactMap { pair in
            guard pair.0.string == "required", case .sequence(let names) = pair.1 else { return pair }
            let kept = Array(names).filter { !nullableProps.contains($0.string ?? "") }
            return kept.isEmpty ? nil : (pair.0, .sequence(Node.Sequence(kept, names.tag, names.style)))
        }
    }
    return (.mapping(Node.Mapping(pairs, map.tag, map.style)), nullable)
}

let args = CommandLine.arguments
guard args.count == 3 else {
    FileHandle.standardError.write(Data("usage: normalize-openapi <in.yaml> <out.yaml>\n".utf8))
    exit(2)
}
do {
    let text = try String(contentsOfFile: args[1], encoding: .utf8)
    guard let root = try Yams.compose(yaml: text) else { throw CocoaError(.fileReadCorruptFile) }
    let (normalized, _) = normalizeSchema(root, root: root)
    let out = try Yams.serialize(node: normalized, width: -1, allowUnicode: true)
    try out.write(toFile: args[2], atomically: true, encoding: .utf8)
} catch {
    FileHandle.standardError.write(Data("normalize-openapi: \(error)\n".utf8))
    exit(1)
}
