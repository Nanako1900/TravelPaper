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
// 6. 只由对象组成的 `allOf` 合并成一个对象（属性按顺序合并，required 取并集）。生成器对 allOf 生成
//    value1、value2 这样的包装，页面里很难用；合并后字段和 JSON 完全一样。含 oneOf 等的 allOf 保持原样。
// 4. 指向别的 schema 某个属性的引用（`$ref: '#/components/schemas/A/properties/b'`）就地展开。
//    生成器只认整个 schema 的引用，否则会把它当成不限类型。
// 7. 「任何 JSON 值」（`oneOf` 里同时有 `null`、数组和对象，例如 ChangeValue）改成不限类型的 schema
//    （生成 `OpenAPIValueContainer`）。生成器把它做成五选一的枚举时，`null`、数组里的 `null`、
//    对象里值为 `null` 的键都解不出来，整个列表跟着失败（新增的一处 `before` 就是 `null`）。
// 8. 读得到的枚举加一个「不认识」的值，按 code / kind 区分的 `oneOf` 加一支「不认识」（见 `Tolerance`）：
//    后端以后多出一个取值，已经装在手机上的 App 只是那一处不认识，不会整页读不出来。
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

let annotationKeys: Set<String> = ["description", "readOnly", "writeOnly", "title", "type", "deprecated", "example", "examples"]

/// 把只由对象组成的 allOf 合并成一个对象。做不到（有非对象或组合关键字）时返回 nil。
func flattenAllOf(_ items: [Node], root: Node) -> [(Node, Node)]? {
    var props: [(Node, Node)] = []
    var required: [String] = []
    for item in items {
        var schema = item
        if let ref = item.mapping?["$ref"]?.string {
            guard ref.hasPrefix("#/components/schemas/"), let target = resolvePointer(ref, in: root) else { return nil }
            schema = target
        }
        guard case .mapping(let m) = normalizeSchema(schema, root: root).0 else { return nil }
        if m["oneOf"] != nil || m["anyOf"] != nil || m["allOf"] != nil { return nil }
        if let type = m["type"]?.string, type != "object" { return nil }
        guard let p = m["properties"]?.mapping else {
            if Set(m.keys.compactMap(\.string)).isSubset(of: annotationKeys) { continue }
            return nil
        }
        for (name, value) in p {
            // 同名属性：allOf 要求两边都满足，留更具体的那个（引用和属性更多），一样时留先出现的。
            if let i = props.firstIndex(where: { $0.0.string == name.string }) {
                if specificity(value) > specificity(props[i].1) { props[i] = (name, value) }
            } else {
                props.append((name, value))
            }
        }
        for r in m["required"]?.sequence ?? [] { if let r = r.string, !required.contains(r) { required.append(r) } }
    }
    var out: [(Node, Node)] = [("type", "object"), ("properties", .mapping(Node.Mapping(props)))]
    if !required.isEmpty { out.append(("required", .sequence(Node.Sequence(required.map { Node($0) })))) }
    return out
}

func specificity(_ node: Node) -> Int {
    switch node {
    case .mapping(let m):
        return m.reduce(0) { sum, pair in
            let own = (pair.0.string == "$ref" || pair.0.string == "properties" || pair.0.string == "enum") ? 1 : 0
            return sum + own + specificity(pair.1)
        }
    case .sequence(let s):
        return s.reduce(0) { $0 + specificity($1) }
    default:
        return 0
    }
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

/// `oneOf` / `anyOf` 里有 `null`、数组和对象：可以是任何 JSON 值（规则 7）。
func isAnyJSONValue(_ map: Node.Mapping) -> Bool {
    guard let options = (map["oneOf"] ?? map["anyOf"])?.sequence else { return false }
    let types = Set(options.compactMap { $0.mapping?["type"]?.string })
    return types.isSuperset(of: ["null", "array", "object"])
}

func normalizeMapping(_ map: Node.Mapping, root: Node) -> (Node, Bool) {
    if isAnyJSONValue(map) {
        let kept = map.filter { $0.0.string == "description" }
        return (.mapping(Node.Mapping(Array(kept))), true)
    }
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
        case "allOf":
            if case .sequence(let items) = value, let flat = flattenAllOf(Array(items), root: root) {
                merged = (merged ?? []) + flat
            } else {
                pairs.append((keyNode, normalizeSchema(value, root: root).0))
            }
        case "properties":
            pairs.append((keyNode, value))
        default:
            pairs.append((keyNode, normalizeSchema(value, root: root).0))
        }
    }

    if let merged {
        // 并进来；外层已有的键（readOnly、description 等）优先，properties 和 required 合起来。
        for (k, v) in merged {
            guard let name = k.string else { continue }
            guard let i = pairs.firstIndex(where: { $0.0.string == name }) else { pairs.append((k, v)); continue }
            if name == "properties", case .mapping(let a) = pairs[i].1, case .mapping(let b) = v {
                var combined = Array(b)
                for (pk, pv) in a {
                    if let j = combined.firstIndex(where: { $0.0.string == pk.string }) { combined[j] = (pk, pv) }
                    else { combined.append((pk, pv)) }
                }
                pairs[i] = (k, .mapping(Node.Mapping(combined)))
            } else if name == "required", case .sequence(let a) = pairs[i].1, case .sequence(let b) = v {
                var names = Array(b)
                for n in a where !names.contains(where: { $0.string == n.string }) { names.append(n) }
                pairs[i] = (k, .sequence(Node.Sequence(names)))
            }
        }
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

// MARK: - 规则 8：服务端将来多出来的取值

/// 契约里的枚举会长大（新的缺口代码、新的日程类型）。已经装在手机上的 App 读到不认识的值时，只有那一处写成
/// 「不认识」，不能让整页读不出来。只改读得到的（2xx 响应里用到的）schema：
/// - 枚举加一个值 `unknownRaw`。生成后 generate-api.sh 给它加上 `TolerantEnum`：不认识的都读成它，写请求时拒绝。
/// - 按 code、kind 之类区分的 `oneOf`（每一支都是对象，同一个必有的属性写死取值）最后加一支 `UnknownVariant`。
///   那几支里用来区分的属性保持严格，否则第一支会把别的都认成自己。
/// - 字符串的 `oneOf` 里有写死取值的一支时，最后加一支不限的字符串。
/// `const`（契约写死只有一个值的）不动。
let unknownRaw = "__unknown__"

func object(_ pairs: [(String, String)]) -> Node {
    .mapping(Node.Mapping(pairs.map { (Node($0.0), Node($0.1)) }))
}

struct Tolerance {
    let root: Node
    var reachable: [String] = []
    /// 作为 oneOf 的一支时用来区分的属性，按 schema 名字。
    var strict: [String: Set<String>] = [:]
    /// 本身是 oneOf 一支的枚举 schema。
    var strictEnums: Set<String> = []

    init(_ root: Node) {
        self.root = root
        for (_, path) in root.mapping?["paths"]?.mapping ?? [:] {
            for (_, op) in path.mapping ?? [:] {
                for (code, response) in op.mapping?["responses"]?.mapping ?? [:] where (code.string ?? "").hasPrefix("2") {
                    walk(response)
                }
            }
        }
    }

    static let componentPrefix = "#/components/schemas/"

    /// 记下用到的 schema，和每个 oneOf 用什么区分。
    mutating func walk(_ node: Node) {
        switch node {
        case .sequence(let s): for n in s { walk(n) }
        case .mapping(let m):
            if let ref = m["$ref"]?.string, let target = resolvePointer(ref, in: root) {
                if ref.hasPrefix(Self.componentPrefix) {
                    let name = String(ref.dropFirst(Self.componentPrefix.count))
                    if !reachable.contains(name) {
                        reachable.append(name)
                        walk(target)
                    }
                } else {
                    walk(target)
                }
                return
            }
            if let options = m["oneOf"]?.sequence {
                let key = discriminator(Array(options))
                for option in options {
                    guard let ref = option.mapping?["$ref"]?.string, ref.hasPrefix(Self.componentPrefix) else { continue }
                    let name = String(ref.dropFirst(Self.componentPrefix.count))
                    if let key { strict[name, default: []].insert(key) }
                    if resolve(option).mapping?["enum"] != nil { strictEnums.insert(name) }
                }
            }
            for (_, value) in m { walk(value) }
        default: break
        }
    }

    func resolve(_ node: Node) -> Node {
        guard let ref = node.mapping?["$ref"]?.string else { return node }
        return resolvePointer(ref, in: root) ?? node
    }

    func isFixedString(_ node: Node) -> Bool {
        guard let m = resolve(node).mapping else { return false }
        if let values = m["enum"]?.sequence { return values.allSatisfy { $0.tag == Tag(.str) || $0.scalar?.style != .plain } }
        guard let const = m["const"] else { return false }
        return m["type"]?.string == "string" || const.bool == nil && const.int == nil
    }

    /// 每一支都是对象、都必有、都写死取值的那个属性。
    func discriminator(_ options: [Node]) -> String? {
        let candidates = options.map { option -> Set<String> in
            guard let m = resolve(option).mapping, let props = m["properties"]?.mapping else { return [] }
            let required = Set(m["required"]?.sequence?.compactMap(\.string) ?? [])
            return Set(props.compactMap { name, value in
                guard let name = name.string, required.contains(name), isFixedString(value) else { return nil }
                return name
            })
        }
        guard options.count > 1, var common = candidates.first else { return nil }
        for c in candidates.dropFirst() { common.formIntersection(c) }
        return common.sorted().first
    }

    func rewrite(_ node: Node, strictProps: Set<String> = [], keepEnum: Bool = false) -> Node {
        switch node {
        case .sequence(let s):
            return .sequence(Node.Sequence(s.map { rewrite($0) }, s.tag, s.style))
        case .mapping(let m):
            let options = m["oneOf"]?.sequence.map { Array($0) } ?? []
            let key = discriminator(options)
            let pairs = m.map { pair -> (Node, Node) in
                switch (pair.0.string, pair.1) {
                case ("enum", .sequence(let values)) where !keepEnum && isFixedString(node):
                    let extra = Node(unknownRaw, Tag(.str), .doubleQuoted)
                    return (pair.0, .sequence(Node.Sequence(Array(values) + [extra], values.tag, values.style)))
                case ("properties", .mapping(let props)):
                    let next = props.map { ($0.0, rewrite($0.1, keepEnum: strictProps.contains($0.0.string ?? ""))) }
                    return (pair.0, .mapping(Node.Mapping(next, props.tag, props.style)))
                case ("oneOf", _):
                    var next = options.map { rewrite($0, strictProps: key.map { [$0] } ?? [], keepEnum: true) }
                    if key != nil {
                        next.append(object([("$ref", Self.componentPrefix + "UnknownVariant")]))
                    } else if options.contains(where: isFixedString), options.allSatisfy(isFixedString) {
                        next.append(object([("type", "string")]))
                    }
                    return (pair.0, .sequence(Node.Sequence(next)))
                default:
                    return (pair.0, rewrite(pair.1))
                }
            }
            return .mapping(Node.Mapping(pairs, m.tag, m.style))
        default:
            return node
        }
    }

    func applied() -> Node {
        guard var top = root.mapping, var components = top["components"]?.mapping,
              var schemas = components["schemas"]?.mapping else { return root }
        for name in reachable {
            guard let schema = schemas[name] else { continue }
            schemas[name] = rewrite(schema, strictProps: strict[name] ?? [], keepEnum: strictEnums.contains(name))
        }
        schemas[Node("UnknownVariant")] = .mapping(Node.Mapping([
            (Node("type"), Node("object")),
            (Node("description"), Node("不认识的一种（契约以后新增的）。原样留着，不显示也不发回去。只在生成 App 的代码时加上。")),
            (Node("additionalProperties"), Node("true", Tag(.bool))),
        ]))
        components["schemas"] = .mapping(schemas)
        top["components"] = .mapping(components)
        return .mapping(top)
    }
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
    let out = try Yams.serialize(node: Tolerance(normalized).applied(), width: -1, allowUnicode: true)
    try out.write(toFile: args[2], atomically: true, encoding: .utf8)
} catch {
    FileHandle.standardError.write(Data("normalize-openapi: \(error)\n".utf8))
    exit(1)
}
