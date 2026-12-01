import Foundation

/// One symbol the person can pick for a system. The list is curated (not every SF Symbol) so that every choice is
/// a thing people can name, and the matcher has words to score against (design/ideas.drill-in-navigation.md §7).
public struct CuratedSymbol: Identifiable, Hashable, Sendable {
    /// The SF Symbol name, also the identity: this is what is stored when a symbol is picked.
    public typealias ID = String

    public let id: ID
    /// The plain English name: the catalog's source text and the fallback when the catalog is not compiled in.
    let englishName: String
    /// Words that mean this symbol, in lower case. The matcher scores a system's words against these and the plain
    /// name's words, and the picker's search looks through them.
    let keywords: [String]
    /// The folded words the matcher compares against: the keywords plus the words of the plain name.
    let stems: [String]

    init(_ id: ID, _ englishName: String, _ keywords: String) {
        self.id = id
        self.englishName = englishName
        let keywords = keywords.split(separator: " ").map(String.init)
        self.keywords = keywords
        stems = SymbolWords.words(englishName + " " + keywords.joined(separator: " "))
    }

    /// The name VoiceOver reads and the picker's tooltip shows ("Payments", never "creditcard").
    public var plainName: String { SystemIconText.plainName(of: self) }
}

/// The curated symbols, in list order (ties in the matcher go to the earlier symbol). Every name here must exist on
/// the deployment target (macOS 26); the unit test for that is owed under nav-12. Spoken names live in
/// `Resources/SystemIcons.xcstrings` as `icons.name.<symbol>`.
public enum CuratedSymbols {
    /// The symbol for "nothing matched": a plain stack, the same one a system has before it is named.
    public static let generic: CuratedSymbol.ID = "square.stack.3d.up"

    public static let all: [CuratedSymbol] = list

    /// Look up by symbol name. Built once: the list is fixed.
    public static func symbol(_ id: CuratedSymbol.ID) -> CuratedSymbol? { byID[id] }

    private static let byID: [CuratedSymbol.ID: CuratedSymbol] = Dictionary(uniqueKeysWithValues: list.map { ($0.id, $0) })

    private static let list: [CuratedSymbol] = [
        CuratedSymbol("square.stack.3d.up", "System", "system module component service package core general platform"),
        CuratedSymbol("shippingbox", "Package", "package bundle release artifact dependency distribution deploy deployment"),
        CuratedSymbol("cube", "Module", "module component unit block engine part"),
        CuratedSymbol("puzzlepiece.extension", "Plugin", "plugin extension addon integration connector module"),
        CuratedSymbol("gearshape", "Settings", "settings config configuration preferences options setup"),
        CuratedSymbol("gearshape.2", "Engine", "engine process pipeline runtime worker processor machinery"),
        CuratedSymbol("wrench.and.screwdriver", "Tools", "tools tooling utility util maintenance devtools scripts helper"),
        CuratedSymbol("hammer", "Build", "build compile make ci toolchain construction"),
        CuratedSymbol("terminal", "Command line", "cli command shell terminal console script prompt"),
        CuratedSymbol("chevron.left.forwardslash.chevron.right", "Code", "code source sdk library lib program programming developer"),
        CuratedSymbol("curlybraces", "Data format", "json schema syntax parser template format structure"),
        CuratedSymbol("function", "Functions", "function lambda compute math formula calculation algorithm"),
        CuratedSymbol("number", "Numbers", "numbers count counter numeric digits quantity"),
        CuratedSymbol("server.rack", "Servers", "server api backend daemon service host rack rpc"),
        CuratedSymbol("externaldrive", "Storage drive", "storage disk drive volume persistence blob"),
        CuratedSymbol("cylinder.split.1x2", "Database", "database db sql store data sqlite postgres table records"),
        CuratedSymbol("tray.full", "Queue", "queue inbox jobs batch backlog pending tray"),
        CuratedSymbol("archivebox", "Archive", "archive retention legacy old cold deprecated"),
        CuratedSymbol("doc.text", "Documents", "document docs doc text readme guide wiki file markdown"),
        CuratedSymbol("doc.on.doc", "Copies", "copy clone duplicate replicate mirror template"),
        CuratedSymbol("folder", "Folder", "folder directory files filesystem path tree"),
        CuratedSymbol("books.vertical", "Library", "library catalog reference collection knowledge shelf"),
        CuratedSymbol("book", "Book", "manual handbook book documentation reference spec"),
        CuratedSymbol("newspaper", "News", "news feed blog changelog press announcement article publication"),
        CuratedSymbol("note.text", "Notes", "notes note memo scratch jot notepad"),
        CuratedSymbol("list.bullet", "List", "list items index inventory registry directory entries"),
        CuratedSymbol("checklist", "Checklist", "checklist tasks todo qa checks validation review verify"),
        CuratedSymbol("checkmark.seal", "Verified", "verify verified certification compliance trust approval attestation quality"),
        CuratedSymbol("shield", "Security", "security protect safe guard firewall defense safety"),
        CuratedSymbol("lock", "Lock", "lock secure encrypt encryption private secret vault crypto keystore"),
        CuratedSymbol("key", "Keys", "key credential token apikey secret license keys"),
        CuratedSymbol("person", "Person", "person user profile member individual customer"),
        CuratedSymbol("person.2", "Accounts", "account users auth team people identity members accounts"),
        CuratedSymbol("person.crop.circle", "Profile", "profile avatar user account identity me"),
        CuratedSymbol("person.badge.key", "Sign in", "login signin authentication auth sso oauth identity password"),
        CuratedSymbol("person.3", "Community", "community group org organization teams social crowd"),
        CuratedSymbol("building.2", "Company", "company tenant enterprise office business workspace organisation"),
        CuratedSymbol("creditcard", "Payments", "billing payment payments invoice checkout subscription stripe card charge"),
        CuratedSymbol("cart", "Shopping cart", "cart shop commerce ecommerce order orders purchase basket"),
        CuratedSymbol("dollarsign.circle", "Money", "money price pricing cost finance revenue budget currency fee ledger"),
        CuratedSymbol("chart.bar", "Reports", "chart report reports analytics metrics stats statistics dashboard reporting"),
        CuratedSymbol("chart.line.uptrend.xyaxis", "Growth", "growth trend performance monitoring telemetry usage kpi insight"),
        CuratedSymbol("chart.pie", "Breakdown", "breakdown share distribution portion pie allocation"),
        CuratedSymbol("gauge.with.dots.needle.67percent", "Gauge", "gauge speed latency benchmark load throughput capacity"),
        CuratedSymbol("waveform", "Signals", "signal audio waveform trace tracing stream events wave"),
        CuratedSymbol("waveform.path.ecg", "Health checks", "health healthcheck heartbeat uptime probe status liveness vitals"),
        CuratedSymbol("stethoscope", "Diagnostics", "diagnostics diagnose doctor debug troubleshoot inspect"),
        CuratedSymbol("ladybug", "Bugs", "bug bugs defect issue issues debugging fix crash"),
        CuratedSymbol("exclamationmark.triangle", "Warnings", "warning warnings alert risk error errors failure problem"),
        CuratedSymbol("bell", "Notifications", "notification notifications notify push reminder alerts alert"),
        CuratedSymbol("envelope", "Mail", "mail email notify message smtp inbox newsletter letter"),
        CuratedSymbol("paperplane", "Send", "send publish dispatch deliver outbound sender delivery"),
        CuratedSymbol("bubble.left", "Messages", "message messages chat comment conversation discuss talk"),
        CuratedSymbol("bubble.left.and.bubble.right", "Conversations", "chat conversation messaging support feedback discussion thread"),
        CuratedSymbol("phone", "Phone", "phone call voice telephony sms dial"),
        CuratedSymbol("megaphone", "Announcements", "announce marketing campaign broadcast promote advert outreach"),
        CuratedSymbol("network", "Network", "network networking topology mesh nodes peers lan"),
        CuratedSymbol("wifi", "Wireless", "wifi wireless connectivity connection offline online reachability"),
        CuratedSymbol("antenna.radiowaves.left.and.right", "Broadcast", "broadcast radio websocket realtime pubsub subscribe live"),
        CuratedSymbol("globe", "Web", "web website site internet http url public global locale language international"),
        CuratedSymbol("link", "Links", "link links webhook hyperlink redirect reference anchor"),
        CuratedSymbol("arrow.triangle.2.circlepath", "Sync", "sync synchronize refresh replication update loop reconcile"),
        CuratedSymbol("arrow.triangle.branch", "Branches", "branch branches git merge fork workflow vcs version versioning"),
        CuratedSymbol("arrow.up.arrow.down", "Transfer", "transfer upload download io transport throughput exchange"),
        CuratedSymbol("icloud", "Cloud", "cloud icloud hosting remote saas aws gcp azure hosted"),
        CuratedSymbol("cloud.bolt", "Serverless", "serverless faas lambda bolt storm edge"),
        CuratedSymbol("square.and.arrow.up", "Export", "export share publish release outbox"),
        CuratedSymbol("square.and.arrow.down", "Import", "import ingest intake receive inbound load"),
        CuratedSymbol("cpu", "Processor", "cpu processor compute hardware kernel chip firmware embedded silicon"),
        CuratedSymbol("memorychip", "Memory", "memory ram cache allocator heap buffer"),
        CuratedSymbol("display", "Display", "display screen monitor desktop ui frontend view"),
        CuratedSymbol("macwindow", "Window", "window app application desktop shell gui client windows"),
        CuratedSymbol("iphone", "Phone app", "mobile ios iphone smartphone handset"),
        CuratedSymbol("laptopcomputer", "Laptop", "laptop mac macos device developer workstation notebook"),
        CuratedSymbol("keyboard", "Keyboard", "keyboard input shortcut shortcuts keybinding typing hotkey"),
        CuratedSymbol("camera", "Camera", "camera photo capture snapshot lens"),
        CuratedSymbol("photo", "Images", "image images photo picture media asset assets thumbnail gallery"),
        CuratedSymbol("video", "Video", "video recording clip movie film footage"),
        CuratedSymbol("music.note", "Music", "music audio sound song track playlist"),
        CuratedSymbol("mic", "Microphone", "microphone voice speech dictation mic podcast"),
        CuratedSymbol("speaker.wave.2", "Sound", "sound speaker volume playback loudspeaker"),
        CuratedSymbol("paintbrush", "Design", "design theme style styling brush css appearance branding visual"),
        CuratedSymbol("paintpalette", "Colours", "color colour colors colours palette tokens swatch"),
        CuratedSymbol("pencil", "Edit", "edit editor write compose author draft editing"),
        CuratedSymbol("textformat", "Typography", "font fonts typography text type format typeface"),
        CuratedSymbol("character.book.closed", "Languages", "localization i18n translation translate language dictionary locale glossary"),
        CuratedSymbol("magnifyingglass", "Search", "search find query lookup index discover discovery"),
        CuratedSymbol("doc.text.magnifyingglass", "Inspect", "inspect audit analyze analysis lint examine scan"),
        CuratedSymbol("eye", "View", "view preview observe visible monitor watch viewer reader visibility"),
        CuratedSymbol("binoculars", "Explore", "explore survey scout discover overview look"),
        CuratedSymbol("slider.horizontal.3", "Controls", "controls filter filters tuning adjust parameters tweak sliders"),
        CuratedSymbol("switch.2", "Toggles", "toggle flag flags feature switch switches options"),
        CuratedSymbol("timer", "Timer", "timer timeout duration stopwatch countdown elapsed"),
        CuratedSymbol("clock", "Clock", "time clock scheduler cron schedule delay hours"),
        CuratedSymbol("calendar", "Calendar", "calendar date dates event planning release agenda"),
        CuratedSymbol("hourglass", "Waiting", "wait waiting delay throttle rate limit backoff hourglass"),
        CuratedSymbol("stopwatch", "Performance", "performance speed benchmark fast latency profiling"),
        CuratedSymbol("bolt", "Power", "power energy instant trigger electric quick"),
        CuratedSymbol("sparkles", "Magic", "magic ai smart assistant generate suggest intelligence sparkle"),
        CuratedSymbol("wand.and.stars", "Automation", "automation wizard generator rules automate wand"),
        CuratedSymbol("brain", "Intelligence", "ml model learning inference neural brain cognition"),
        CuratedSymbol("atom", "Core science", "core science physics research fundamental atom"),
        CuratedSymbol("flask", "Experiments", "experiment experiments lab prototype sandbox trial chemistry"),
        CuratedSymbol("testtube.2", "Testing", "testing tests test fixtures spec specs assertion"),
        CuratedSymbol("checkmark.circle", "Done", "done complete success passing ok approved finished"),
        CuratedSymbol("xmark.octagon", "Blocked", "failure blocked reject deny stop halt denied"),
        CuratedSymbol("flag", "Milestones", "milestone milestones goal marker roadmap flag target"),
        CuratedSymbol("bookmark", "Bookmarks", "bookmark bookmarks saved reading later saved"),
        CuratedSymbol("star", "Favourites", "favorite favourite rating star featured quality favorites"),
        CuratedSymbol("tag", "Tags", "tag tags label labels category taxonomy labelling"),
        CuratedSymbol("barcode", "Barcode", "barcode sku scan inventory product products"),
        CuratedSymbol("qrcode", "QR code", "qr pairing qrcode scanner"),
        CuratedSymbol("printer", "Printing", "print printing printer paper pdf hardcopy"),
        CuratedSymbol("paperclip", "Attachments", "attachment attachments attach upload paperclip enclosure"),
        CuratedSymbol("map", "Map", "map maps geography navigation region places atlas"),
        CuratedSymbol("mappin.and.ellipse", "Location", "location place address geo pin locator venue"),
        CuratedSymbol("location", "GPS", "gps tracking position navigate locate whereabouts"),
        CuratedSymbol("car", "Vehicles", "car transport vehicle driving fleet ride automotive"),
        CuratedSymbol("airplane", "Travel", "travel flight booking trip airline airport"),
        CuratedSymbol("house", "Home", "home house main start landing homepage household"),
        CuratedSymbol("building.columns", "Institution", "bank government institution legal civic public treasury"),
        CuratedSymbol("scalemass", "Legal", "legal law terms privacy licence policy compliance justice"),
        CuratedSymbol("graduationcap", "Learning", "learning education school training onboarding course tutorial teaching"),
        CuratedSymbol("lightbulb", "Ideas", "idea ideas insight tips concept proposal inspiration"),
        CuratedSymbol("questionmark.circle", "Help", "help faq question questions answers support"),
        CuratedSymbol("info.circle", "Information", "info about details information notice"),
        CuratedSymbol("lifepreserver", "Support", "support helpdesk assist rescue recover recovery lifeline"),
        CuratedSymbol("cross.case", "Medical", "medical clinic healthcare patient hospital clinical"),
        CuratedSymbol("fork.knife", "Food", "food restaurant recipe menu meal dining kitchen"),
        CuratedSymbol("gift", "Rewards", "gift rewards promo referral loyalty coupon gifts bonus"),
        CuratedSymbol("trophy", "Achievements", "achievement awards leaderboard gamification win trophy competition"),
        CuratedSymbol("trash", "Cleanup", "delete trash cleanup purge remove gc garbage deletion"),
        CuratedSymbol("arrow.counterclockwise", "Restore", "undo restore rollback revert recovery redo reset"),
        CuratedSymbol("clock.arrow.circlepath", "History", "history versions timeline recent past revision revisions"),
        CuratedSymbol("list.bullet.rectangle", "Logs", "logs logging log journal trace events audit record"),
        CuratedSymbol("scroll", "Records", "record ledger spec scroll register chronicle"),
        CuratedSymbol("rectangle.stack", "Cards", "cards deck stack pages slides card"),
        CuratedSymbol("rectangle.grid.2x2", "Grid", "grid layout overview widgets tiles panels"),
        CuratedSymbol("sidebar.left", "Sidebar", "sidebar navigation panel nav menu sidebars"),
        CuratedSymbol("square.grid.3x3", "Apps", "apps launcher catalog marketplace applications suite"),
        CuratedSymbol("square.3.layers.3d", "Layers", "layers layer architecture tiers tier stack levels"),
        CuratedSymbol("point.3.connected.trianglepath.dotted", "Graph", "graph dependency dependencies relationships connections links topology"),
        CuratedSymbol("arrow.triangle.turn.up.right.diamond", "Routing", "route routing path flow pipeline router gateway directions"),
        CuratedSymbol("arrow.left.arrow.right", "Bridge", "bridge proxy adapter translate convert interop conversion exchange"),
        CuratedSymbol("lock.rotation", "Rotation", "rotate rotation rekey renew refreshing"),
        CuratedSymbol("hand.raised", "Permissions", "permission permissions consent access rbac roles acl authorization"),
        CuratedSymbol("checkmark.shield", "Compliance", "compliance audit certified regulation checked assurance"),
        CuratedSymbol("eye.slash", "Privacy", "privacy hidden redact anonymous mask incognito"),
        CuratedSymbol("text.alignleft", "Content", "content copy writing cms prose paragraph"),
        CuratedSymbol("square.and.pencil", "Compose", "compose write new draft authoring create"),
        CuratedSymbol("quote.bubble", "Quotes", "quote quotes testimonial review reviews citation"),
        CuratedSymbol("text.bubble", "Comments", "comment comments annotation annotations remarks reply"),
        CuratedSymbol("list.clipboard", "Forms", "form forms survey clipboard intake request questionnaire"),
        CuratedSymbol("box.truck", "Shipping", "shipping delivery logistics fulfillment freight deliver truck"),
        CuratedSymbol("list.bullet.indent", "Hierarchy", "hierarchy tree outline nesting taxonomy indent structure"),
        CuratedSymbol("cursorarrow.click", "Clicks", "click clicks pointer mouse interaction cursor"),
        CuratedSymbol("doc.zipper", "Compression", "zip compress compression bundle zipped archive"),
        CuratedSymbol("icloud.and.arrow.up", "Backup", "backup backups snapshot disaster dr offsite"),
        CuratedSymbol("rectangle.3.group", "Groups", "group groups cluster workspace collection set"),
        CuratedSymbol("circle.hexagongrid", "Cluster", "cluster mesh shard distributed kubernetes nodes k8s fleet"),
    ]
}
