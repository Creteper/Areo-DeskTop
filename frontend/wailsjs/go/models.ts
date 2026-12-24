export namespace main {
	
	export class AIModelOption {
	    providerId: string;
	    providerName: string;
	    modelId: string;
	    disabled: boolean;
	    reason?: string;
	
	    static createFrom(source: any = {}) {
	        return new AIModelOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.providerId = source["providerId"];
	        this.providerName = source["providerName"];
	        this.modelId = source["modelId"];
	        this.disabled = source["disabled"];
	        this.reason = source["reason"];
	    }
	}
	export class AIProvider {
	    id: string;
	    name: string;
	    protocol: string;
	    baseUrl: string;
	    apiKey: string;
	    isCustom: boolean;
	    requiresKey: boolean;
	    accountLoggedIn?: boolean;
	    accountLabel?: string;
	    accountToken?: string;
	
	    static createFrom(source: any = {}) {
	        return new AIProvider(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.protocol = source["protocol"];
	        this.baseUrl = source["baseUrl"];
	        this.apiKey = source["apiKey"];
	        this.isCustom = source["isCustom"];
	        this.requiresKey = source["requiresKey"];
	        this.accountLoggedIn = source["accountLoggedIn"];
	        this.accountLabel = source["accountLabel"];
	        this.accountToken = source["accountToken"];
	    }
	}
	export class AppSettings {
	    startDate: string;
	    autoStart: boolean;
	    autoUpdate: boolean;
	    globalPopupEnabled: boolean;
	    reminderStyle: string;
	    toastPosition: string;
	    soundEnabled: boolean;
	    snoozeMinutes: number;
	    workdaysOnly: boolean;
	    minimizeToTrayOnClose: boolean;
	    closeBehavior: string;
	    launcherEnabled: boolean;
	    launcherHotkey: string;
	    screenshotEnabled: boolean;
	    screenshotHotkey: string;
	    aiProviders: AIProvider[];
	    translateProviderId: string;
	    translateModel: string;
	    translateTargetLang: string;
	    launcherTheme: string;
	    launcherSelectionStyle: string;
	    launcherRadius: string;
	    launcherWidth: number;
	    launcherMaxResults: number;
	    launcherShowSubtitle: boolean;
	    launcherDefaultSearchEngine: string;
	    launcherFallbackSearchEngine: string;
	
	    static createFrom(source: any = {}) {
	        return new AppSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.startDate = source["startDate"];
	        this.autoStart = source["autoStart"];
	        this.autoUpdate = source["autoUpdate"];
	        this.globalPopupEnabled = source["globalPopupEnabled"];
	        this.reminderStyle = source["reminderStyle"];
	        this.toastPosition = source["toastPosition"];
	        this.soundEnabled = source["soundEnabled"];
	        this.snoozeMinutes = source["snoozeMinutes"];
	        this.workdaysOnly = source["workdaysOnly"];
	        this.minimizeToTrayOnClose = source["minimizeToTrayOnClose"];
	        this.closeBehavior = source["closeBehavior"];
	        this.launcherEnabled = source["launcherEnabled"];
	        this.launcherHotkey = source["launcherHotkey"];
	        this.screenshotEnabled = source["screenshotEnabled"];
	        this.screenshotHotkey = source["screenshotHotkey"];
	        this.aiProviders = this.convertValues(source["aiProviders"], AIProvider);
	        this.translateProviderId = source["translateProviderId"];
	        this.translateModel = source["translateModel"];
	        this.translateTargetLang = source["translateTargetLang"];
	        this.launcherTheme = source["launcherTheme"];
	        this.launcherSelectionStyle = source["launcherSelectionStyle"];
	        this.launcherRadius = source["launcherRadius"];
	        this.launcherWidth = source["launcherWidth"];
	        this.launcherMaxResults = source["launcherMaxResults"];
	        this.launcherShowSubtitle = source["launcherShowSubtitle"];
	        this.launcherDefaultSearchEngine = source["launcherDefaultSearchEngine"];
	        this.launcherFallbackSearchEngine = source["launcherFallbackSearchEngine"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TimelineItem {
	    id: string;
	    title: string;
	    startDate: string;
	    endDate: string;
	    color: string;
	    done: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TimelineItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.startDate = source["startDate"];
	        this.endDate = source["endDate"];
	        this.color = source["color"];
	        this.done = source["done"];
	    }
	}
	export class ReviewItem {
	    id: string;
	    date: string;
	    topic: string;
	    reason: string;
	    resolved: boolean;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ReviewItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.date = source["date"];
	        this.topic = source["topic"];
	        this.reason = source["reason"];
	        this.resolved = source["resolved"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class TodoItem {
	    id: string;
	    blockId: string;
	    title: string;
	    done: boolean;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new TodoItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.blockId = source["blockId"];
	        this.title = source["title"];
	        this.done = source["done"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class DailyLog {
	    date: string;
	    completedBlockIds: string[];
	    skippedBlockIds: string[];
	    uncheckedBlockIds: string[];
	    rested: boolean;
	    triggeredKeys: string[];
	    todos: TodoItem[];
	    reviews: ReviewItem[];
	
	    static createFrom(source: any = {}) {
	        return new DailyLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.completedBlockIds = source["completedBlockIds"];
	        this.skippedBlockIds = source["skippedBlockIds"];
	        this.uncheckedBlockIds = source["uncheckedBlockIds"];
	        this.rested = source["rested"];
	        this.triggeredKeys = source["triggeredKeys"];
	        this.todos = this.convertValues(source["todos"], TodoItem);
	        this.reviews = this.convertValues(source["reviews"], ReviewItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ScheduleBlock {
	    id: string;
	    startTime: string;
	    endTime: string;
	    title: string;
	    subtitle: string;
	    description: string;
	    tip: string;
	    category: string;
	    accentColor: string;
	    durationLabel: string;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ScheduleBlock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.startTime = source["startTime"];
	        this.endTime = source["endTime"];
	        this.title = source["title"];
	        this.subtitle = source["subtitle"];
	        this.description = source["description"];
	        this.tip = source["tip"];
	        this.category = source["category"];
	        this.accentColor = source["accentColor"];
	        this.durationLabel = source["durationLabel"];
	        this.enabled = source["enabled"];
	    }
	}
	export class AppState {
	    blocks: ScheduleBlock[];
	    settings: AppSettings;
	    logs: Record<string, DailyLog>;
	    timelineItems: TimelineItem[];
	    launcherCounts: Record<string, number>;
	    launcherHiddenIds: string[];
	    launcherPinnedByQuery: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new AppState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.blocks = this.convertValues(source["blocks"], ScheduleBlock);
	        this.settings = this.convertValues(source["settings"], AppSettings);
	        this.logs = this.convertValues(source["logs"], DailyLog, true);
	        this.timelineItems = this.convertValues(source["timelineItems"], TimelineItem);
	        this.launcherCounts = source["launcherCounts"];
	        this.launcherHiddenIds = source["launcherHiddenIds"];
	        this.launcherPinnedByQuery = source["launcherPinnedByQuery"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class LauncherItem {
	    id: string;
	    title: string;
	    subtitle: string;
	    action: string;
	    kind: string;
	    badge: string;
	    iconData: string;
	    colorHex: string;
	    score: number;
	    pinned: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LauncherItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.subtitle = source["subtitle"];
	        this.action = source["action"];
	        this.kind = source["kind"];
	        this.badge = source["badge"];
	        this.iconData = source["iconData"];
	        this.colorHex = source["colorHex"];
	        this.score = source["score"];
	        this.pinned = source["pinned"];
	    }
	}
	export class OCRWord {
	    text: string;
	    x: number;
	    y: number;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new OCRWord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class OCRLine {
	    text: string;
	    translatedText?: string;
	    x: number;
	    y: number;
	    width: number;
	    height: number;
	    words: OCRWord[];
	
	    static createFrom(source: any = {}) {
	        return new OCRLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.translatedText = source["translatedText"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.words = this.convertValues(source["words"], OCRWord);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OCRResult {
	    imageDataUri: string;
	    imageWidth: number;
	    imageHeight: number;
	    language: string;
	    fullText: string;
	    translatedFull?: string;
	    lines: OCRLine[];
	    loading: boolean;
	    translating: boolean;
	    mode: string;
	    targetLang?: string;
	    error?: string;
	    translateError?: string;
	
	    static createFrom(source: any = {}) {
	        return new OCRResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imageDataUri = source["imageDataUri"];
	        this.imageWidth = source["imageWidth"];
	        this.imageHeight = source["imageHeight"];
	        this.language = source["language"];
	        this.fullText = source["fullText"];
	        this.translatedFull = source["translatedFull"];
	        this.lines = this.convertValues(source["lines"], OCRLine);
	        this.loading = source["loading"];
	        this.translating = source["translating"];
	        this.mode = source["mode"];
	        this.targetLang = source["targetLang"];
	        this.error = source["error"];
	        this.translateError = source["translateError"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class PillState {
	    dock: string;
	    collapsed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PillState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dock = source["dock"];
	        this.collapsed = source["collapsed"];
	    }
	}
	export class PopupPayload {
	    triggerId: string;
	    block: ScheduleBlock;
	    kind: string;
	    style: string;
	    title: string;
	    message: string;
	    triggeredAt: string;
	    isPreview: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PopupPayload(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.triggerId = source["triggerId"];
	        this.block = this.convertValues(source["block"], ScheduleBlock);
	        this.kind = source["kind"];
	        this.style = source["style"];
	        this.title = source["title"];
	        this.message = source["message"];
	        this.triggeredAt = source["triggeredAt"];
	        this.isPreview = source["isPreview"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class RuntimeStatus {
	    nowIso: string;
	    todayDate: string;
	    weekdayLabel: string;
	    currentTime: string;
	    scheduleActive: boolean;
	    restedToday: boolean;
	    totalStudyDays: number;
	    currentStreakDays: number;
	    daysUntilStart: number;
	    activeBlock?: ScheduleBlock;
	    activeProgress: number;
	    remainingSeconds: number;
	    nextBlock?: ScheduleBlock;
	    secondsToNext: number;
	    windowMode: string;
	    pillState: PillState;
	    activePopup?: PopupPayload;
	    autoStartReg: boolean;
	    launcherIndexCount: number;
	    launcherHotkeyRegistered: boolean;
	    screenshotHotkeyRegistered: boolean;
	    executablePath: string;
	    dataFilePath: string;
	    appVersion: string;
	
	    static createFrom(source: any = {}) {
	        return new RuntimeStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nowIso = source["nowIso"];
	        this.todayDate = source["todayDate"];
	        this.weekdayLabel = source["weekdayLabel"];
	        this.currentTime = source["currentTime"];
	        this.scheduleActive = source["scheduleActive"];
	        this.restedToday = source["restedToday"];
	        this.totalStudyDays = source["totalStudyDays"];
	        this.currentStreakDays = source["currentStreakDays"];
	        this.daysUntilStart = source["daysUntilStart"];
	        this.activeBlock = this.convertValues(source["activeBlock"], ScheduleBlock);
	        this.activeProgress = source["activeProgress"];
	        this.remainingSeconds = source["remainingSeconds"];
	        this.nextBlock = this.convertValues(source["nextBlock"], ScheduleBlock);
	        this.secondsToNext = source["secondsToNext"];
	        this.windowMode = source["windowMode"];
	        this.pillState = this.convertValues(source["pillState"], PillState);
	        this.activePopup = this.convertValues(source["activePopup"], PopupPayload);
	        this.autoStartReg = source["autoStartReg"];
	        this.launcherIndexCount = source["launcherIndexCount"];
	        this.launcherHotkeyRegistered = source["launcherHotkeyRegistered"];
	        this.screenshotHotkeyRegistered = source["screenshotHotkeyRegistered"];
	        this.executablePath = source["executablePath"];
	        this.dataFilePath = source["dataFilePath"];
	        this.appVersion = source["appVersion"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	export class UpdateStatus {
	    state: string;
	    currentVersion: string;
	    latestVersion?: string;
	    releaseUrl?: string;
	    releaseNotes?: string;
	    assetName?: string;
	    assetUrl?: string;
	    checksumUrl?: string;
	    progress: number;
	    verifiedSha256?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.releaseUrl = source["releaseUrl"];
	        this.releaseNotes = source["releaseNotes"];
	        this.assetName = source["assetName"];
	        this.assetUrl = source["assetUrl"];
	        this.checksumUrl = source["checksumUrl"];
	        this.progress = source["progress"];
	        this.verifiedSha256 = source["verifiedSha256"];
	        this.error = source["error"];
	    }
	}

}

