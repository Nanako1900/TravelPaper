import Foundation
import Testing
@testable import TravelPaper

enum RouteSample {
    static func leg(_ from: String?, _ to: String?, mode: String = "walk", maps: String? = nil) throws -> Leg {
        try decodeSchema("""
        {"id":"l-\(from ?? "stay")-\(to ?? "stay")",\(Sample.stamp),"date":"2026-12-13",
         "from_item_id":\(ItinerarySample.q(from)),"to_item_id":\(ItinerarySample.q(to)),"mode":"\(mode)","line":null,
         "minutes":10,"cost":null,"cost_per_person":false,"note":null,"maps_url":\(ItinerarySample.q(maps))}
        """)
    }

    static func item(_ id: String, place: String?) throws -> Item {
        try ItinerarySample.item(id, title: id, extra: place.map { #","place":{"name":"\#($0)","address":null,"maps_url":null}"# } ?? "")
    }
}

/// pages/route/routeLogic.test.ts（buildRoute、gapMapsUrl）
@Suite struct RouteLayoutTests {
    @Test func pairsNeighboursWithTheirLegsAndAddsStayEndsOnlyWhenThereIsAStay() throws {
        let items = [try RouteSample.item("a", place: "A"), try RouteSample.item("b", place: "B"), try RouteSample.item("c", place: "C")]
        let legs = [try RouteSample.leg("a", "b"), try RouteSample.leg("b", "c")]
        let r = RouteLogic.build(items: items, legs: legs, morning: nil, night: "河畔旅舍")
        #expect(r.start == nil)
        #expect(r.between.count == items.count - 1)
        #expect(r.between.allSatisfy { $0.leg != nil })
        #expect(r.end?.from?.id == "c")
        #expect(r.end?.to == nil)
        #expect(r.end?.leg == nil)
    }

    @Test func aStartLegCountsEvenWithoutAMorningStay() throws {
        let items = [try RouteSample.item("a", place: "A")]
        let r = RouteLogic.build(items: items, legs: [try RouteSample.leg(nil, "a")], morning: nil, night: nil)
        #expect(r.start?.leg != nil)
        #expect(r.end == nil)
        #expect(r.between.isEmpty)
    }

    @Test func isEmptyForAnEmptyDay() {
        #expect(RouteLogic.build(items: [], legs: [], morning: "x", night: "y") == RouteLayout(start: nil, between: [], end: nil))
    }
}

@Suite struct RouteMapsTests {
    func query(_ url: URL?, _ name: String) -> String? {
        url.flatMap { URLComponents(url: $0, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == name }?.value }
    }

    @Test func prefersTheLegsOwnSafeURLAndIgnoresUnsafeOnes() throws {
        let a = try RouteSample.item("a", place: "A"), b = try RouteSample.item("b", place: "B")
        let own = "https://www.google.com/maps/dir/?api=1&origin=X&destination=Y"
        let gap = RouteGap(id: "k", from: a, to: b, leg: try RouteSample.leg("a", "b", maps: own))
        #expect(RouteLogic.gapMapsURL(gap, morning: nil, night: nil)?.absoluteString == own)
        let bad = RouteGap(id: "k", from: a, to: b, leg: try RouteSample.leg("a", "b", maps: "javascript:alert(1)"))
        #expect(query(RouteLogic.gapMapsURL(bad, morning: nil, night: nil), "travelmode") == "walking")
    }

    @Test func rebuildsAnIncompleteStoredLinkAndGivesNoneWhenAnEndHasNoPlace() throws {
        let a = try RouteSample.item("a", place: "A"), b = try RouteSample.item("b", place: "B")
        let empty = try RouteSample.leg("a", "b", maps: "https://www.google.com/maps/dir/?api=1&travelmode=transit")
        #expect(query(RouteLogic.gapMapsURL(RouteGap(id: "k", from: a, to: b, leg: empty), morning: nil, night: nil),
                      "origin") == "A")
        let noPlace = try RouteSample.item("n", place: nil)
        #expect(RouteLogic.gapMapsURL(RouteGap(id: "k", from: noPlace, to: b, leg: empty), morning: nil, night: nil) == nil)
    }

    @Test func usesTheStayForAMissingEndAndGivesUpWithoutAPlace() throws {
        let a = try RouteSample.item("a", place: "A")
        let leg = try RouteSample.leg("a", nil)
        let url = RouteLogic.gapMapsURL(RouteGap(id: "k", from: a, to: nil, leg: leg), morning: nil,
                                        night: PlaceLike(name: "H", address: nil))
        #expect(query(url, "destination") == "H")
        #expect(RouteLogic.gapMapsURL(RouteGap(id: "k", from: a, to: nil, leg: leg), morning: nil, night: nil) == nil)
    }

    @Test func noLegMeansNoLink() throws {
        let a = try RouteSample.item("a", place: "A"), b = try RouteSample.item("b", place: "B")
        #expect(RouteLogic.gapMapsURL(RouteGap(id: "k", from: a, to: b, leg: nil), morning: nil, night: nil) == nil)
    }

    /// lib/maps.ts：值都编码，多站不选方式，少于两个地点没有「看这一天」。
    @Test func buildsTheDayAndNavigationLinksLikeTheWeb() throws {
        let places = [PlaceLike(name: "雾川站", address: nil), PlaceLike(name: "河畔旅舍", address: "1-2 河畔&东"),
                      PlaceLike(name: "老街", address: nil)]
        let day = try #require(Maps.dayRouteURL(places))
        #expect(query(day, "origin") == "雾川站")
        #expect(query(day, "destination") == "老街")
        #expect(query(day, "waypoints") == "河畔旅舍 1-2 河畔&东")
        #expect(query(day, "travelmode") == nil)
        #expect(day.absoluteString.contains("%26"))
        #expect(Maps.dayRouteURL(Array(places.prefix(1))) == nil)
        let nav = try #require(Maps.navigateURL(PlaceLike(name: "星原山庄", address: nil)))
        #expect(query(nav, "travelmode") == "transit")
        #expect(query(nav, "origin") == nil)
        #expect(Maps.legURL(from: PlaceLike(name: " ", address: nil), to: places[0], mode: .walk) == nil)
        #expect(query(Maps.legURL(from: places[0], to: places[1], mode: .taxi), "travelmode") == "driving")
        #expect(query(Maps.legURL(from: places[0], to: places[1], mode: .bike), "travelmode") == "bicycling")
        #expect(query(Maps.legURL(from: places[0], to: places[1], mode: .bus), "travelmode") == "transit")
        let many = (1...12).map { PlaceLike(name: "P\($0)", address: nil) }
        #expect(query(Maps.dayRouteURL(many), "waypoints")?.split(separator: "|").count == Maps.maxWaypoints)
    }

    @Test func knowsOnlyTheTwoOfficialBookingSites() {
        #expect(RouteLogic.bookingSite("jp.smartex")?.name == "smartEX")
        #expect(RouteLogic.bookingSite("jp.ekinet")?.url.absoluteString == "https://www.eki-net.com/")
        #expect(RouteLogic.bookingSite("cn.12306") == nil)
        #expect(RouteLogic.bookingSite(nil) == nil)
    }
}

/// copy/route.ts 里带判断的函数：每个分支都和网页逐字一样。
@Suite struct RouteCopyTests {
    @Test func subtitleSkipsWhatIsMissing() {
        #expect(RouteCopy.subtitle(city: "雾川", stay: "河畔旅舍") == "雾川 · 当晚住 河畔旅舍")
        #expect(RouteCopy.subtitle(city: nil, stay: "河畔旅舍") == "当晚住 河畔旅舍")
        #expect(RouteCopy.subtitle(city: "雾川", stay: nil) == "雾川")
        #expect(RouteCopy.subtitle(city: nil, stay: nil) == "")
        #expect(RouteCopy.stayName(nil) == "住处")
        #expect(RouteCopy.stayName("星原山庄") == "星原山庄")
    }

    @Test func ticketLines() {
        #expect(RouteCopy.times(depart: "11:12", arrive: "13:20") == "11:12 出发，13:20 到")
        #expect(RouteCopy.times(depart: "11:12", arrive: nil) == "11:12 出发")
        #expect(RouteCopy.times(depart: nil, arrive: "13:20") == "13:20 到")
        #expect(RouteCopy.times(depart: nil, arrive: nil) == nil)
        #expect(RouteCopy.service("特急", number: "星风 3 号") == "特急 星风 3 号")
        #expect(RouteCopy.service("特急", number: nil) == "特急")
        #expect(RouteCopy.fillIn(date: "12/12", from: "雾川", to: "星原", pax: 3, seat: "指定席")
                == "照着填：12/12 · 雾川 → 星原 · 3 人 · 指定席")
        #expect(RouteCopy.fillIn(date: "12/12", from: "雾川", to: "星原", pax: 3, seat: nil) == "照着填：12/12 · 雾川 → 星原 · 3 人")
    }

    @Test func stayLines() {
        #expect(RouteCopy.checkIn("12/10", time: "15:00") == "入住 12/10 15:00 起")
        #expect(RouteCopy.checkIn("12/10", time: nil) == "入住 12/10")
        #expect(RouteCopy.checkOut("12/12", time: "11:00") == "退房 12/12 11:00 前")
        #expect(RouteCopy.checkOut("12/12", time: nil) == "退房 12/12")
        #expect(RouteCopy.room("三人间", guests: 3) == "三人间 · 3 人")
        #expect(RouteCopy.room(nil, guests: 2) == "2 人")
        #expect(RouteCopy.room("双人间", guests: nil) == "双人间")
        #expect(RouteCopy.room(nil, guests: nil) == nil)
    }
}
