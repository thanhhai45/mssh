export namespace applock {
	
	export class State {
	    enabled: boolean;
	    locked: boolean;
	    reason: string;
	    retryAfter: number;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.locked = source["locked"];
	        this.reason = source["reason"];
	        this.retryAfter = source["retryAfter"];
	    }
	}

}

export namespace docker {
	
	export class Container {
	    id: string;
	    name: string;
	    image: string;
	    state: string;
	    status: string;
	    health: string;
	    exitCode: number;
	    ports: string;
	    composeProject: string;
	    createdAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Container(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.image = source["image"];
	        this.state = source["state"];
	        this.status = source["status"];
	        this.health = source["health"];
	        this.exitCode = source["exitCode"];
	        this.ports = source["ports"];
	        this.composeProject = source["composeProject"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class Mount {
	    type: string;
	    source: string;
	    destination: string;
	    readOnly: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Mount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.source = source["source"];
	        this.destination = source["destination"];
	        this.readOnly = source["readOnly"];
	    }
	}
	export class Details {
	    id: string;
	    name: string;
	    image: string;
	    state: string;
	    exitCode: number;
	    oomKilled: boolean;
	    createdAt: number;
	    startedAt: number;
	    restartPolicy: string;
	    restartCount: number;
	    networks: string[];
	    mounts: Mount[];
	    ports: string[];
	    logs: string[];
	
	    static createFrom(source: any = {}) {
	        return new Details(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.image = source["image"];
	        this.state = source["state"];
	        this.exitCode = source["exitCode"];
	        this.oomKilled = source["oomKilled"];
	        this.createdAt = source["createdAt"];
	        this.startedAt = source["startedAt"];
	        this.restartPolicy = source["restartPolicy"];
	        this.restartCount = source["restartCount"];
	        this.networks = source["networks"];
	        this.mounts = this.convertValues(source["mounts"], Mount);
	        this.ports = source["ports"];
	        this.logs = source["logs"];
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
	
	export class Point {
	    at: number;
	    cpuPercent: number;
	    memoryBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new Point(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.cpuPercent = source["cpuPercent"];
	        this.memoryBytes = source["memoryBytes"];
	    }
	}
	export class Stats {
	    name: string;
	    cpuPercent: number;
	    memoryBytes: number;
	    memoryLimit: number;
	    memoryPercent: number;
	
	    static createFrom(source: any = {}) {
	        return new Stats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.cpuPercent = source["cpuPercent"];
	        this.memoryBytes = source["memoryBytes"];
	        this.memoryLimit = source["memoryLimit"];
	        this.memoryPercent = source["memoryPercent"];
	    }
	}
	export class Update {
	    connectionId: string;
	    state: string;
	    message: string;
	    version: string;
	    containers: Container[];
	    stats: Stats[];
	    measured: boolean;
	    troubled: number;
	    watching: boolean;
	    checkedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Update(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionId = source["connectionId"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.version = source["version"];
	        this.containers = this.convertValues(source["containers"], Container);
	        this.stats = this.convertValues(source["stats"], Stats);
	        this.measured = source["measured"];
	        this.troubled = source["troubled"];
	        this.watching = source["watching"];
	        this.checkedAt = source["checkedAt"];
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
	export class Snapshot {
	    latest: Update;
	    history: Record<string, Array<Point>>;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.latest = this.convertValues(source["latest"], Update);
	        this.history = this.convertValues(source["history"], Array<Point>, true);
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
	

}

export namespace files {
	
	export class Entry {
	    name: string;
	    path: string;
	    isDir: boolean;
	    isLink: boolean;
	    size: number;
	    modifiedAt: number;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.isDir = source["isDir"];
	        this.isLink = source["isLink"];
	        this.size = source["size"];
	        this.modifiedAt = source["modifiedAt"];
	        this.mode = source["mode"];
	    }
	}
	export class Listing {
	    path: string;
	    parent: string;
	    entries: Entry[];
	
	    static createFrom(source: any = {}) {
	        return new Listing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.parent = source["parent"];
	        this.entries = this.convertValues(source["entries"], Entry);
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
	export class Transfer {
	    id: string;
	    sessionId: string;
	    direction: string;
	    name: string;
	    source: string;
	    destination: string;
	    done: number;
	    total: number;
	    state: string;
	    message: string;
	    startedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Transfer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.sessionId = source["sessionId"];
	        this.direction = source["direction"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.destination = source["destination"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.startedAt = source["startedAt"];
	    }
	}

}

export namespace logs {
	
	export class Line {
	    text: string;
	    level: string;
	    markStart?: number;
	    markEnd?: number;
	
	    static createFrom(source: any = {}) {
	        return new Line(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.level = source["level"];
	        this.markStart = source["markStart"];
	        this.markEnd = source["markEnd"];
	    }
	}
	export class Preview {
	    state: string;
	    message: string;
	    lines: Line[];
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.message = source["message"];
	        this.lines = this.convertValues(source["lines"], Line);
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
	export class Update {
	    connectionId: string;
	    sourceId: string;
	    run: number;
	    state: string;
	    message: string;
	    first: number;
	    lines: Line[];
	    dropped: number;
	    perSecond: number;
	    errors: number;
	    warnings: number;
	
	    static createFrom(source: any = {}) {
	        return new Update(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionId = source["connectionId"];
	        this.sourceId = source["sourceId"];
	        this.run = source["run"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.first = source["first"];
	        this.lines = this.convertValues(source["lines"], Line);
	        this.dropped = source["dropped"];
	        this.perSecond = source["perSecond"];
	        this.errors = source["errors"];
	        this.warnings = source["warnings"];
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

}

export namespace main {
	
	export class ContainerView {
	    details: docker.Details;
	    lines: logs.Line[];
	
	    static createFrom(source: any = {}) {
	        return new ContainerView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.details = this.convertValues(source["details"], docker.Details);
	        this.lines = this.convertValues(source["lines"], logs.Line);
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
	export class MachineMetrics {
	    latest?: metrics.Update;
	    history: metrics.Point[];
	
	    static createFrom(source: any = {}) {
	        return new MachineMetrics(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.latest = this.convertValues(source["latest"], metrics.Update);
	        this.history = this.convertValues(source["history"], metrics.Point);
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
	export class UpdateBlockers {
	    sessions: number;
	    transfers: number;
	
	    static createFrom(source: any = {}) {
	        return new UpdateBlockers(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessions = source["sessions"];
	        this.transfers = source["transfers"];
	    }
	}

}

export namespace metrics {
	
	export class Disk {
	    mount: string;
	    filesystem: string;
	    totalBytes: number;
	    usedBytes: number;
	    availableBytes: number;
	    inodesTotal: number;
	    inodesUsed: number;
	
	    static createFrom(source: any = {}) {
	        return new Disk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mount = source["mount"];
	        this.filesystem = source["filesystem"];
	        this.totalBytes = source["totalBytes"];
	        this.usedBytes = source["usedBytes"];
	        this.availableBytes = source["availableBytes"];
	        this.inodesTotal = source["inodesTotal"];
	        this.inodesUsed = source["inodesUsed"];
	    }
	}
	export class Forecast {
	    daysUntilFull: number;
	
	    static createFrom(source: any = {}) {
	        return new Forecast(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.daysUntilFull = source["daysUntilFull"];
	    }
	}
	export class Point {
	    at: number;
	    cpu: number;
	    memory: number;
	    diskRoot: number;
	    received: number;
	    sent: number;
	    load1: number;
	
	    static createFrom(source: any = {}) {
	        return new Point(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = source["at"];
	        this.cpu = source["cpu"];
	        this.memory = source["memory"];
	        this.diskRoot = source["diskRoot"];
	        this.received = source["received"];
	        this.sent = source["sent"];
	        this.load1 = source["load1"];
	    }
	}
	export class Process {
	    pid: number;
	    user: string;
	    cpuPercent: number;
	    memoryBytes: number;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new Process(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.user = source["user"];
	        this.cpuPercent = source["cpuPercent"];
	        this.memoryBytes = source["memoryBytes"];
	        this.command = source["command"];
	    }
	}
	export class Sample {
	    // Go type: time
	    at: any;
	    cpuPercent?: number;
	    corePercents: number[];
	    cores: number;
	    memoryTotalBytes: number;
	    memoryUsedBytes: number;
	    memoryCacheBytes: number;
	    swapTotalBytes: number;
	    swapUsedBytes: number;
	    receivedPerSecond?: number;
	    sentPerSecond?: number;
	    load: number[];
	    uptimeSeconds: number;
	    disks: Disk[];
	
	    static createFrom(source: any = {}) {
	        return new Sample(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = this.convertValues(source["at"], null);
	        this.cpuPercent = source["cpuPercent"];
	        this.corePercents = source["corePercents"];
	        this.cores = source["cores"];
	        this.memoryTotalBytes = source["memoryTotalBytes"];
	        this.memoryUsedBytes = source["memoryUsedBytes"];
	        this.memoryCacheBytes = source["memoryCacheBytes"];
	        this.swapTotalBytes = source["swapTotalBytes"];
	        this.swapUsedBytes = source["swapUsedBytes"];
	        this.receivedPerSecond = source["receivedPerSecond"];
	        this.sentPerSecond = source["sentPerSecond"];
	        this.load = source["load"];
	        this.uptimeSeconds = source["uptimeSeconds"];
	        this.disks = this.convertValues(source["disks"], Disk);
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
	export class Update {
	    connectionId: string;
	    state: string;
	    message: string;
	    sample?: Sample;
	    point?: Point;
	
	    static createFrom(source: any = {}) {
	        return new Update(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionId = source["connectionId"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.sample = this.convertValues(source["sample"], Sample);
	        this.point = this.convertValues(source["point"], Point);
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

}

export namespace probe {
	
	export class Runtime {
	    name: string;
	    version: string;
	    path: string;
	    manager: string;
	
	    static createFrom(source: any = {}) {
	        return new Runtime(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.path = source["path"];
	        this.manager = source["manager"];
	    }
	}
	export class Machine {
	    os: string;
	    osId: string;
	    osVersion: string;
	    kernel: string;
	    architecture: string;
	    hostname: string;
	    cores: number;
	    cpuModel: string;
	    rebootRequired: boolean;
	    instanceType: string;
	    runtimes: Runtime[];
	
	    static createFrom(source: any = {}) {
	        return new Machine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.os = source["os"];
	        this.osId = source["osId"];
	        this.osVersion = source["osVersion"];
	        this.kernel = source["kernel"];
	        this.architecture = source["architecture"];
	        this.hostname = source["hostname"];
	        this.cores = source["cores"];
	        this.cpuModel = source["cpuModel"];
	        this.rebootRequired = source["rebootRequired"];
	        this.instanceType = source["instanceType"];
	        this.runtimes = this.convertValues(source["runtimes"], Runtime);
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
	export class Updates {
	    manager: string;
	    count: number;
	    security?: number;
	
	    static createFrom(source: any = {}) {
	        return new Updates(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.manager = source["manager"];
	        this.count = source["count"];
	        this.security = source["security"];
	    }
	}
	export class Report {
	    connectionId: string;
	    state: string;
	    message: string;
	    machine?: Machine;
	    updates?: Updates;
	    checkingUpdates: boolean;
	    // Go type: time
	    probedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connectionId = source["connectionId"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.machine = this.convertValues(source["machine"], Machine);
	        this.updates = this.convertValues(source["updates"], Updates);
	        this.checkingUpdates = source["checkingUpdates"];
	        this.probedAt = this.convertValues(source["probedAt"], null);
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
	

}

export namespace session {
	
	export class Info {
	    sessionId: string;
	    connectionId: string;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.connectionId = source["connectionId"];
	    }
	}

}

export namespace store {
	
	export class Connection {
	    id: string;
	    workspaceId: string;
	    name: string;
	    kind: string;
	    target: string;
	    port: number;
	    username: string;
	    authMethod: string;
	    keyPath: string;
	    awsProfile: string;
	    awsRegion: string;
	    extra: string;
	    color: string;
	    sortOrder: number;
	    createdAt: number;
	    updatedAt: number;
	    lastUsedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Connection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.workspaceId = source["workspaceId"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.authMethod = source["authMethod"];
	        this.keyPath = source["keyPath"];
	        this.awsProfile = source["awsProfile"];
	        this.awsRegion = source["awsRegion"];
	        this.extra = source["extra"];
	        this.color = source["color"];
	        this.sortOrder = source["sortOrder"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	    }
	}
	export class ConnectionInput {
	    name: string;
	    kind: string;
	    target: string;
	    port: number;
	    username: string;
	    authMethod: string;
	    keyPath: string;
	    awsProfile: string;
	    awsRegion: string;
	    extra: string;
	    color: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.port = source["port"];
	        this.username = source["username"];
	        this.authMethod = source["authMethod"];
	        this.keyPath = source["keyPath"];
	        this.awsProfile = source["awsProfile"];
	        this.awsRegion = source["awsRegion"];
	        this.extra = source["extra"];
	        this.color = source["color"];
	    }
	}
	export class LogSource {
	    id: string;
	    connectionId: string;
	    name: string;
	    kind: string;
	    target: string;
	    useSudo: boolean;
	    highlight: boolean;
	    position: number;
	    createdAt: number;
	
	    static createFrom(source: any = {}) {
	        return new LogSource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.connectionId = source["connectionId"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.useSudo = source["useSudo"];
	        this.highlight = source["highlight"];
	        this.position = source["position"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class LogSourceInput {
	    name: string;
	    kind: string;
	    target: string;
	    useSudo: boolean;
	    highlight: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LogSourceInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.useSudo = source["useSudo"];
	        this.highlight = source["highlight"];
	    }
	}
	export class ParsedSSHCommand {
	    username: string;
	    host: string;
	    port: number;
	    keyPath: string;
	
	    static createFrom(source: any = {}) {
	        return new ParsedSSHCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.username = source["username"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.keyPath = source["keyPath"];
	    }
	}
	export class ResolvedAWS {
	    profile: string;
	    region: string;
	
	    static createFrom(source: any = {}) {
	        return new ResolvedAWS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile = source["profile"];
	        this.region = source["region"];
	    }
	}
	export class SessionLogEntry {
	    id: string;
	    connectionId: string;
	    workspaceId: string;
	    connectionName: string;
	    workspaceName: string;
	    kind: string;
	    target: string;
	    username: string;
	    awsProfile: string;
	    awsRegion: string;
	    awsCredentialsSource: string;
	    openedAt: number;
	    closedAt: number;
	    endReason: string;
	    endMessage: string;
	    reconnectOf: string;
	
	    static createFrom(source: any = {}) {
	        return new SessionLogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.connectionId = source["connectionId"];
	        this.workspaceId = source["workspaceId"];
	        this.connectionName = source["connectionName"];
	        this.workspaceName = source["workspaceName"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.username = source["username"];
	        this.awsProfile = source["awsProfile"];
	        this.awsRegion = source["awsRegion"];
	        this.awsCredentialsSource = source["awsCredentialsSource"];
	        this.openedAt = source["openedAt"];
	        this.closedAt = source["closedAt"];
	        this.endReason = source["endReason"];
	        this.endMessage = source["endMessage"];
	        this.reconnectOf = source["reconnectOf"];
	    }
	}
	export class SessionLogFilter {
	    workspaceId: string;
	    connectionId: string;
	    from: number;
	    to: number;
	    limit: number;
	
	    static createFrom(source: any = {}) {
	        return new SessionLogFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.workspaceId = source["workspaceId"];
	        this.connectionId = source["connectionId"];
	        this.from = source["from"];
	        this.to = source["to"];
	        this.limit = source["limit"];
	    }
	}
	export class Workspace {
	    id: string;
	    name: string;
	    color: string;
	    awsProfile: string;
	    awsRegion: string;
	    awsCredentialsSource: string;
	    awsAccessKeyId: string;
	    sortOrder: number;
	    createdAt: number;
	    updatedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Workspace(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.color = source["color"];
	        this.awsProfile = source["awsProfile"];
	        this.awsRegion = source["awsRegion"];
	        this.awsCredentialsSource = source["awsCredentialsSource"];
	        this.awsAccessKeyId = source["awsAccessKeyId"];
	        this.sortOrder = source["sortOrder"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class WorkspaceInput {
	    name: string;
	    color: string;
	    awsProfile: string;
	    awsRegion: string;
	    awsCredentialsSource: string;
	    awsAccessKeyId: string;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.color = source["color"];
	        this.awsProfile = source["awsProfile"];
	        this.awsRegion = source["awsRegion"];
	        this.awsCredentialsSource = source["awsCredentialsSource"];
	        this.awsAccessKeyId = source["awsAccessKeyId"];
	    }
	}

}

export namespace transport {
	
	export class AWSShellPreview {
	    accessKeyId: string;
	    hasSecretAccessKey: boolean;
	    hasSessionToken: boolean;
	    region: string;
	    profile: string;
	
	    static createFrom(source: any = {}) {
	        return new AWSShellPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.accessKeyId = source["accessKeyId"];
	        this.hasSecretAccessKey = source["hasSecretAccessKey"];
	        this.hasSessionToken = source["hasSessionToken"];
	        this.region = source["region"];
	        this.profile = source["profile"];
	    }
	}
	export class HostKeyPrompt {
	    host: string;
	    keyType: string;
	    fingerprint: string;
	    knownHostsPath: string;
	
	    static createFrom(source: any = {}) {
	        return new HostKeyPrompt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.keyType = source["keyType"];
	        this.fingerprint = source["fingerprint"];
	        this.knownHostsPath = source["knownHostsPath"];
	    }
	}

}

export namespace update {
	
	export class State {
	    phase: string;
	    current: string;
	    latest: string;
	    percent: number;
	    manual: boolean;
	    message: string;
	    notesUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.phase = source["phase"];
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.percent = source["percent"];
	        this.manual = source["manual"];
	        this.message = source["message"];
	        this.notesUrl = source["notesUrl"];
	    }
	}

}

export namespace vault {
	
	export class SlotInfo {
	    id: string;
	    kind: string;
	    label: string;
	    createdAt: number;
	    lastUsedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new SlotInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.createdAt = source["createdAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	    }
	}

}

