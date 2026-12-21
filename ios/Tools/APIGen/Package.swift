// swift-tools-version: 6.0
// 只在开发机和 CI 上运行的生成工具，不进 App。
// 依赖：Apple 的 swift-openapi-generator，以及它自己已经依赖的 Yams（同一版本），
// 用来在生成前把 OpenAPI 3.1 的可空写法改成生成器认识的样子。
import PackageDescription

let package = Package(
    name: "APIGen",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(url: "https://github.com/apple/swift-openapi-generator", exact: "1.14.4"),
        .package(url: "https://github.com/jpsim/Yams", exact: "6.4.1"),
    ],
    targets: [
        .executableTarget(
            name: "normalize-openapi",
            dependencies: [.product(name: "Yams", package: "Yams")]
        ),
    ]
)
