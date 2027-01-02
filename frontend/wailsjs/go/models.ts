export namespace access {
	
	export class AccountAsk {
	    id: string;
	    invite: string;
	    server: string;
	    user: string;
	    key: string;
	    member: string;
	    name: string;
	    expires: number;
	    account?: string;
	    box?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountAsk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.invite = source["invite"];
	        this.server = source["server"];
	        this.user = source["user"];
	        this.key = source["key"];
	        this.member = source["member"];
	        this.name = source["name"];
	        this.expires = source["expires"];
	        this.account = source["account"];
	        this.box = source["box"];
	    }
	}
	export class AccountAskView {
	    ask: AccountAsk;
	    safety: string;
	    serverName: string;
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountAskView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ask = this.convertValues(source["ask"], AccountAsk);
	        this.safety = source["safety"];
	        this.serverName = source["serverName"];
	        this.fingerprint = source["fingerprint"];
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
	export class AccountInvite {
	    id: string;
	    server: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    hostKey: string;
	    owner: string;
	    ownerName: string;
	    expires: number;
	    account?: string;
	    box?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountInvite(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.server = source["server"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.hostKey = source["hostKey"];
	        this.owner = source["owner"];
	        this.ownerName = source["ownerName"];
	        this.expires = source["expires"];
	        this.account = source["account"];
	        this.box = source["box"];
	    }
	}
	export class AccountInviteView {
	    invite: AccountInvite;
	    safety: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountInviteView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.invite = this.convertValues(source["invite"], AccountInvite);
	        this.safety = source["safety"];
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
	export class AccountInvited {
	    text: string;
	    link: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountInvited(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.link = source["link"];
	    }
	}
	export class ApproveResult {
	    text: string;
	    reply?: string;
	    sent?: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new ApproveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.reply = source["reply"];
	        this.sent = source["sent"];
	        this.error = source["error"];
	    }
	}
	export class Approved {
	    reply: string;
	    sent: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Approved(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reply = source["reply"];
	        this.sent = source["sent"];
	    }
	}
	export class Ask {
	    id: string;
	    server: string;
	    user: string;
	    key: string;
	    seconds: number;
	    reason: string;
	    member: string;
	    name: string;
	    expires: number;
	    account?: string;
	    box?: string;
	
	    static createFrom(source: any = {}) {
	        return new Ask(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.server = source["server"];
	        this.user = source["user"];
	        this.key = source["key"];
	        this.seconds = source["seconds"];
	        this.reason = source["reason"];
	        this.member = source["member"];
	        this.name = source["name"];
	        this.expires = source["expires"];
	        this.account = source["account"];
	        this.box = source["box"];
	    }
	}
	export class Policy {
	    Principal: string;
	    KeyID: string;
	    // Go type: time
	    ValidAfter: any;
	    // Go type: time
	    ValidBefore: any;
	
	    static createFrom(source: any = {}) {
	        return new Policy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Principal = source["Principal"];
	        this.KeyID = source["KeyID"];
	        this.ValidAfter = this.convertValues(source["ValidAfter"], null);
	        this.ValidBefore = this.convertValues(source["ValidBefore"], null);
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
	export class Member {
	    identity: string;
	    fingerprint: string;
	    name: string;
	    // Go type: time
	    pinned: any;
	    account?: string;
	    box?: string;
	    group?: string;
	    users?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Member(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.identity = source["identity"];
	        this.fingerprint = source["fingerprint"];
	        this.name = source["name"];
	        this.pinned = this.convertValues(source["pinned"], null);
	        this.account = source["account"];
	        this.box = source["box"];
	        this.group = source["group"];
	        this.users = source["users"];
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
	export class AskView {
	    ask: Ask;
	    safety: string;
	    known: boolean;
	    member: Member;
	    serverName: string;
	    policy: Policy;
	
	    static createFrom(source: any = {}) {
	        return new AskView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ask = this.convertValues(source["ask"], Ask);
	        this.safety = source["safety"];
	        this.known = source["known"];
	        this.member = this.convertValues(source["member"], Member);
	        this.serverName = source["serverName"];
	        this.policy = this.convertValues(source["policy"], Policy);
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
	export class Asked {
	    request: string;
	    sent: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Asked(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.request = source["request"];
	        this.sent = source["sent"];
	    }
	}
	export class Grant {
	    user: string;
	    principal: string;
	    // Go type: time
	    expires: any;
	    serial: number;
	
	    static createFrom(source: any = {}) {
	        return new Grant(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.user = source["user"];
	        this.principal = source["principal"];
	        this.expires = this.convertValues(source["expires"], null);
	        this.serial = source["serial"];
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
	export class Plan {
	    command: string;
	    terminal: string;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.terminal = source["terminal"];
	    }
	}
	export class GroupChange {
	    plan: Plan;
	    old: string[];
	    added: string[];
	    dropped: string[];
	    members: string[];
	
	    static createFrom(source: any = {}) {
	        return new GroupChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.plan = this.convertValues(source["plan"], Plan);
	        this.old = source["old"];
	        this.added = source["added"];
	        this.dropped = source["dropped"];
	        this.members = source["members"];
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
	export class GroupInvite {
	    id: string;
	    group: string;
	    person: string;
	    owner: string;
	    ownerName: string;
	    expires: number;
	    account?: string;
	    box?: string;
	
	    static createFrom(source: any = {}) {
	        return new GroupInvite(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.group = source["group"];
	        this.person = source["person"];
	        this.owner = source["owner"];
	        this.ownerName = source["ownerName"];
	        this.expires = source["expires"];
	        this.account = source["account"];
	        this.box = source["box"];
	    }
	}
	export class GroupInviteView {
	    invite: GroupInvite;
	    safety: string;
	
	    static createFrom(source: any = {}) {
	        return new GroupInviteView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.invite = this.convertValues(source["invite"], GroupInvite);
	        this.safety = source["safety"];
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
	export class GroupInvited {
	    text: string;
	    link: string;
	    expires: number;
	
	    static createFrom(source: any = {}) {
	        return new GroupInvited(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.link = source["link"];
	        this.expires = source["expires"];
	    }
	}
	export class GroupPlan {
	    setUp: Plan;
	    remove: Plan;
	    list: Plan;
	
	    static createFrom(source: any = {}) {
	        return new GroupPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.setUp = this.convertValues(source["setUp"], Plan);
	        this.remove = this.convertValues(source["remove"], Plan);
	        this.list = this.convertValues(source["list"], Plan);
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
	export class GroupRemoval {
	    group: boolean;
	    members: string[];
	    folders: string[];
	
	    static createFrom(source: any = {}) {
	        return new GroupRemoval(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.members = source["members"];
	        this.folders = source["folders"];
	    }
	}
	export class GroupSpec {
	    name: string;
	    folders: string[];
	
	    static createFrom(source: any = {}) {
	        return new GroupSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.folders = source["folders"];
	    }
	}
	export class GroupState {
	    name: string;
	    members: string[];
	    folders: string[];
	
	    static createFrom(source: any = {}) {
	        return new GroupState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.members = source["members"];
	        this.folders = source["folders"];
	    }
	}
	export class GroupTemplate {
	    name: string;
	    journal: boolean;
	    servers: Record<string, Array<string>>;
	
	    static createFrom(source: any = {}) {
	        return new GroupTemplate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.journal = source["journal"];
	        this.servers = source["servers"];
	    }
	}
	export class Inbox {
	    requests: number;
	    granted: string[];
	    lists: number;
	    joins: number;
	    offers: number;
	    accounts: number;
	    approved: string[];
	
	    static createFrom(source: any = {}) {
	        return new Inbox(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requests = source["requests"];
	        this.granted = source["granted"];
	        this.lists = source["lists"];
	        this.joins = source["joins"];
	        this.offers = source["offers"];
	        this.accounts = source["accounts"];
	        this.approved = source["approved"];
	    }
	}
	export class Invite {
	    server: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    hostKey: string;
	    cas: string[];
	    owner: string;
	    ownerName: string;
	    expires: number;
	    account?: string;
	    box?: string;
	
	    static createFrom(source: any = {}) {
	        return new Invite(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.server = source["server"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.hostKey = source["hostKey"];
	        this.cas = source["cas"];
	        this.owner = source["owner"];
	        this.ownerName = source["ownerName"];
	        this.expires = source["expires"];
	        this.account = source["account"];
	        this.box = source["box"];
	    }
	}
	export class InviteView {
	    invite: Invite;
	    safety: string;
	
	    static createFrom(source: any = {}) {
	        return new InviteView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.invite = this.convertValues(source["invite"], Invite);
	        this.safety = source["safety"];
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
	export class Issued {
	    // Go type: time
	    time: any;
	    member: string;
	    memberName: string;
	    server: string;
	    user: string;
	    // Go type: time
	    expires: any;
	    reason: string;
	    serial: number;
	    request: string;
	    revoked?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Issued(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = this.convertValues(source["time"], null);
	        this.member = source["member"];
	        this.memberName = source["memberName"];
	        this.server = source["server"];
	        this.user = source["user"];
	        this.expires = this.convertValues(source["expires"], null);
	        this.reason = source["reason"];
	        this.serial = source["serial"];
	        this.request = source["request"];
	        this.revoked = source["revoked"];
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
	export class Join {
	    id: string;
	    invite: string;
	    group: string;
	    member: string;
	    name: string;
	    expires: number;
	    account?: string;
	    box?: string;
	
	    static createFrom(source: any = {}) {
	        return new Join(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.invite = source["invite"];
	        this.group = source["group"];
	        this.member = source["member"];
	        this.name = source["name"];
	        this.expires = source["expires"];
	        this.account = source["account"];
	        this.box = source["box"];
	    }
	}
	export class JoinView {
	    join: Join;
	    person: string;
	    safety: string;
	    known: boolean;
	
	    static createFrom(source: any = {}) {
	        return new JoinView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.join = this.convertValues(source["join"], Join);
	        this.person = source["person"];
	        this.safety = source["safety"];
	        this.known = source["known"];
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
	export class Login {
	    time: string;
	    user: string;
	    from: string;
	    keyId: string;
	    serial: number;
	
	    static createFrom(source: any = {}) {
	        return new Login(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.user = source["user"];
	        this.from = source["from"];
	        this.keyId = source["keyId"];
	        this.serial = source["serial"];
	    }
	}
	
	export class PendingView {
	    text: string;
	    view: AskView;
	    group?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new PendingView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.view = this.convertValues(source["view"], AskView);
	        this.group = source["group"];
	        this.error = source["error"];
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
	
	
	export class Removal {
	    account: boolean;
	    principal: boolean;
	    folders: string[];
	    processes: string[];
	    deny: string[];
	    limits: boolean;
	    home: string;
	
	    static createFrom(source: any = {}) {
	        return new Removal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account = source["account"];
	        this.principal = source["principal"];
	        this.folders = source["folders"];
	        this.processes = source["processes"];
	        this.deny = source["deny"];
	        this.limits = source["limits"];
	        this.home = source["home"];
	    }
	}
	export class Scan {
	    secrets: string[];
	    homes: string[];
	    hidepid: boolean;
	    acl: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Scan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.secrets = source["secrets"];
	        this.homes = source["homes"];
	        this.hidepid = source["hidepid"];
	        this.acl = source["acl"];
	    }
	}
	export class SetupPlan {
	    setup: Plan;
	    remove: Plan;
	    dropIn: string;
	
	    static createFrom(source: any = {}) {
	        return new SetupPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.setup = this.convertValues(source["setup"], Plan);
	        this.remove = this.convertValues(source["remove"], Plan);
	        this.dropIn = source["dropIn"];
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
	export class Status {
	    ours: boolean;
	    allowUsers: boolean;
	    version: string;
	    users: string[];
	    badModes: string[];
	    skew: number;
	    cas: string[];
	    blocked: string[];
	    groups: GroupState[];
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ours = source["ours"];
	        this.allowUsers = source["allowUsers"];
	        this.version = source["version"];
	        this.users = source["users"];
	        this.badModes = source["badModes"];
	        this.skew = source["skew"];
	        this.cas = source["cas"];
	        this.blocked = source["blocked"];
	        this.groups = this.convertValues(source["groups"], GroupState);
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
	export class ServerView {
	    status: Status;
	    plan: SetupPlan;
	    mine: boolean;
	    root: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ServerView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = this.convertValues(source["status"], Status);
	        this.plan = this.convertValues(source["plan"], SetupPlan);
	        this.mine = source["mine"];
	        this.root = source["root"];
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
	
	export class SharedCommand {
	    name: string;
	    command: string;
	    tags?: string[];
	
	    static createFrom(source: any = {}) {
	        return new SharedCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.command = source["command"];
	        this.tags = source["tags"];
	    }
	}
	export class SharedServer {
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    hostKey?: string;
	    group?: string;
	    notes?: string;
	
	    static createFrom(source: any = {}) {
	        return new SharedServer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.hostKey = source["hostKey"];
	        this.group = source["group"];
	        this.notes = source["notes"];
	    }
	}
	export class SharedList {
	    version: number;
	    owner: string;
	    ownerName: string;
	    servers: SharedServer[];
	    commands: SharedCommand[];
	
	    static createFrom(source: any = {}) {
	        return new SharedList(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.owner = source["owner"];
	        this.ownerName = source["ownerName"];
	        this.servers = this.convertValues(source["servers"], SharedServer);
	        this.commands = this.convertValues(source["commands"], SharedCommand);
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
	export class Shared {
	    owner: string;
	    list: SharedList;
	
	    static createFrom(source: any = {}) {
	        return new Shared(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.list = this.convertValues(source["list"], SharedList);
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
	
	
	
	
	export class UserPlan {
	    create: Plan;
	    remove: Plan;
	    list: Plan;
	
	    static createFrom(source: any = {}) {
	        return new UserPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.create = this.convertValues(source["create"], Plan);
	        this.remove = this.convertValues(source["remove"], Plan);
	        this.list = this.convertValues(source["list"], Plan);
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
	export class UserSpec {
	    name: string;
	    server: string;
	    folders: string[];
	    journal: boolean;
	    // Go type: time
	    expires: any;
	    group?: string;
	
	    static createFrom(source: any = {}) {
	        return new UserSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.server = source["server"];
	        this.folders = source["folders"];
	        this.journal = source["journal"];
	        this.expires = this.convertValues(source["expires"], null);
	        this.group = source["group"];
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

export namespace ansibleinv {
	
	export class Issue {
	    code: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new Issue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.detail = source["detail"];
	    }
	}
	export class Candidate {
	    name: string;
	    groups: string[];
	    address: string;
	    user: string;
	    port: number;
	    keyFile?: string;
	    proxyJump?: string;
	    notes?: Issue[];
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.groups = source["groups"];
	        this.address = source["address"];
	        this.user = source["user"];
	        this.port = source["port"];
	        this.keyFile = source["keyFile"];
	        this.proxyJump = source["proxyJump"];
	        this.notes = this.convertValues(source["notes"], Issue);
	        this.exists = source["exists"];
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
	
	export class Skipped {
	    name: string;
	    groups: string[];
	    issue: Issue;
	
	    static createFrom(source: any = {}) {
	        return new Skipped(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.groups = source["groups"];
	        this.issue = this.convertValues(source["issue"], Issue);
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
	export class Listing {
	    path: string;
	    hosts: Candidate[];
	    skipped: Skipped[];
	    groups: string[];
	
	    static createFrom(source: any = {}) {
	        return new Listing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.hosts = this.convertValues(source["hosts"], Candidate);
	        this.skipped = this.convertValues(source["skipped"], Skipped);
	        this.groups = source["groups"];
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

export namespace app {
	
	export class BenchConfig {
	    render: boolean;
	    preset: string;
	    widgets: number;
	    picture: boolean;
	    terminalTabs: number;
	
	    static createFrom(source: any = {}) {
	        return new BenchConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.render = source["render"];
	        this.preset = source["preset"];
	        this.widgets = source["widgets"];
	        this.picture = source["picture"];
	        this.terminalTabs = source["terminalTabs"];
	    }
	}
	export class CredentialView {
	    id: string;
	    name: string;
	    user: string;
	    auth: string;
	    keyPath?: string;
	    updatedAt?: string;
	    hasSecret: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CredentialView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.user = source["user"];
	        this.auth = source["auth"];
	        this.keyPath = source["keyPath"];
	        this.updatedAt = source["updatedAt"];
	        this.hasSecret = source["hasSecret"];
	    }
	}
	export class FleetRun {
	    id: string;
	    jobs: fleet.Job[];
	
	    static createFrom(source: any = {}) {
	        return new FleetRun(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.jobs = this.convertValues(source["jobs"], fleet.Job);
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
	export class KeyfileInfo {
	    data: string;
	    file: string;
	    fingerprint: string;
	    problem: string;
	
	    static createFrom(source: any = {}) {
	        return new KeyfileInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.data = source["data"];
	        this.file = source["file"];
	        this.fingerprint = source["fingerprint"];
	        this.problem = source["problem"];
	    }
	}
	export class KeyfileOpened {
	    key?: sshkeys.LocalKey;
	    problem: string;
	    left: number;
	    word: string;
	
	    static createFrom(source: any = {}) {
	        return new KeyfileOpened(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = this.convertValues(source["key"], sshkeys.LocalKey);
	        this.problem = source["problem"];
	        this.left = source["left"];
	        this.word = source["word"];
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
	export class KeyfileSaved {
	    path: string;
	    code: string[];
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new KeyfileSaved(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.code = source["code"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class ServerInput {
	    id: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    auth: string;
	    keyPath?: string;
	    color?: string;
	    tag?: string;
	    group?: string;
	    notes?: string;
	    jumpID?: string;
	    proxyCommand?: string;
	    proxyTrust?: string;
	    controlPath?: string;
	    distro?: string;
	    mac?: string;
	    updatedAt?: string;
	    version?: number;
	    protocol?: string;
	    domain?: string;
	    kind?: string;
	    wslDistro?: string;
	    password: string;
	    passphrase: string;
	    credentialID?: string;
	
	    static createFrom(source: any = {}) {
	        return new ServerInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.auth = source["auth"];
	        this.keyPath = source["keyPath"];
	        this.color = source["color"];
	        this.tag = source["tag"];
	        this.group = source["group"];
	        this.notes = source["notes"];
	        this.jumpID = source["jumpID"];
	        this.proxyCommand = source["proxyCommand"];
	        this.proxyTrust = source["proxyTrust"];
	        this.controlPath = source["controlPath"];
	        this.distro = source["distro"];
	        this.mac = source["mac"];
	        this.updatedAt = source["updatedAt"];
	        this.version = source["version"];
	        this.protocol = source["protocol"];
	        this.domain = source["domain"];
	        this.kind = source["kind"];
	        this.wslDistro = source["wslDistro"];
	        this.password = source["password"];
	        this.passphrase = source["passphrase"];
	        this.credentialID = source["credentialID"];
	    }
	}
	export class ServerView {
	    id: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    auth: string;
	    keyPath?: string;
	    color?: string;
	    tag?: string;
	    group?: string;
	    notes?: string;
	    jumpID?: string;
	    proxyCommand?: string;
	    proxyTrust?: string;
	    controlPath?: string;
	    distro?: string;
	    mac?: string;
	    updatedAt?: string;
	    version?: number;
	    protocol?: string;
	    domain?: string;
	    kind?: string;
	    wslDistro?: string;
	    hasPassword: boolean;
	    hasPassphrase: boolean;
	    state: string;
	    gitOnly: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ServerView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.auth = source["auth"];
	        this.keyPath = source["keyPath"];
	        this.color = source["color"];
	        this.tag = source["tag"];
	        this.group = source["group"];
	        this.notes = source["notes"];
	        this.jumpID = source["jumpID"];
	        this.proxyCommand = source["proxyCommand"];
	        this.proxyTrust = source["proxyTrust"];
	        this.controlPath = source["controlPath"];
	        this.distro = source["distro"];
	        this.mac = source["mac"];
	        this.updatedAt = source["updatedAt"];
	        this.version = source["version"];
	        this.protocol = source["protocol"];
	        this.domain = source["domain"];
	        this.kind = source["kind"];
	        this.wslDistro = source["wslDistro"];
	        this.hasPassword = source["hasPassword"];
	        this.hasPassphrase = source["hasPassphrase"];
	        this.state = source["state"];
	        this.gitOnly = source["gitOnly"];
	    }
	}
	export class SupportInfo {
	    version: string;
	    os: string;
	    logPath: string;
	    logTail: string;
	
	    static createFrom(source: any = {}) {
	        return new SupportInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.os = source["os"];
	        this.logPath = source["logPath"];
	        this.logTail = source["logTail"];
	    }
	}
	export class SyncDevicesResult {
	    devices: sync.Device[];
	    showsSystems: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncDevicesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.devices = this.convertValues(source["devices"], sync.Device);
	        this.showsSystems = source["showsSystems"];
	        this.error = source["error"];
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
	export class SyncKeysResult {
	    state?: string;
	    kit?: sync.EmergencyKit;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncKeysResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.kit = this.convertValues(source["kit"], sync.EmergencyKit);
	        this.error = source["error"];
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
	export class SyncLinkAnswer {
	    state?: sync.LinkState;
	    preview?: link.Preview;
	    result?: link.Result;
	    restore?: link.RestorePlan;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncLinkAnswer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = this.convertValues(source["state"], sync.LinkState);
	        this.preview = this.convertValues(source["preview"], link.Preview);
	        this.result = this.convertValues(source["result"], link.Result);
	        this.restore = this.convertValues(source["restore"], link.RestorePlan);
	        this.error = source["error"];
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
	export class SyncProfileResult {
	    status: sync.Status;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncProfileResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = this.convertValues(source["status"], sync.Status);
	        this.error = source["error"];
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
	export class UsersJoined {
	    server: store.Server;
	    asked: access.Asked;
	    key: sshkeys.LocalKey;
	
	    static createFrom(source: any = {}) {
	        return new UsersJoined(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.server = this.convertValues(source["server"], store.Server);
	        this.asked = this.convertValues(source["asked"], access.Asked);
	        this.key = this.convertValues(source["key"], sshkeys.LocalKey);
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

export namespace apperr {
	
	export class Error {
	    code: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Error(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	    }
	}

}

export namespace appimport {
	
	export class Candidate {
	    id: string;
	    name: string;
	    group?: string;
	    address: string;
	    user: string;
	    port: number;
	    keyFile?: string;
	    password?: boolean;
	    passwordImported?: boolean;
	    proxyCommand?: string;
	    via?: string;
	    notes?: string[];
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.group = source["group"];
	        this.address = source["address"];
	        this.user = source["user"];
	        this.port = source["port"];
	        this.keyFile = source["keyFile"];
	        this.password = source["password"];
	        this.passwordImported = source["passwordImported"];
	        this.proxyCommand = source["proxyCommand"];
	        this.via = source["via"];
	        this.notes = source["notes"];
	        this.exists = source["exists"];
	    }
	}
	export class Skipped {
	    name: string;
	    reason: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new Skipped(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.reason = source["reason"];
	        this.detail = source["detail"];
	    }
	}
	export class Listing {
	    path: string;
	    sessions: Candidate[];
	    skipped: Skipped[];
	
	    static createFrom(source: any = {}) {
	        return new Listing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.sessions = this.convertValues(source["sessions"], Candidate);
	        this.skipped = this.convertValues(source["skipped"], Skipped);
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

export namespace assistant {
	
	export class Info {
	    path: string;
	    version: string;
	    problem: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.version = source["version"];
	        this.problem = source["problem"];
	        this.detail = source["detail"];
	    }
	}

}

export namespace audit {
	
	export class Entry {
	    id: number;
	    time: number;
	    serverID: string;
	    app: string;
	    command: string;
	    exit: number;
	    durMs: number;
	    mutating?: boolean;
	    input?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.serverID = source["serverID"];
	        this.app = source["app"];
	        this.command = source["command"];
	        this.exit = source["exit"];
	        this.durMs = source["durMs"];
	        this.mutating = source["mutating"];
	        this.input = source["input"];
	    }
	}

}

export namespace conn {
	
	export class PinnedKey {
	    type: string;
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new PinnedKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class HostKeyChange {
	    serverID: string;
	    host: string;
	    keyType: string;
	    fingerprint: string;
	    old: PinnedKey[];
	
	    static createFrom(source: any = {}) {
	        return new HostKeyChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serverID = source["serverID"];
	        this.host = source["host"];
	        this.keyType = source["keyType"];
	        this.fingerprint = source["fingerprint"];
	        this.old = this.convertValues(source["old"], PinnedKey);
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
	
	export class ProxyPlan {
	    command: string;
	    hash: string;
	
	    static createFrom(source: any = {}) {
	        return new ProxyPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.hash = source["hash"];
	    }
	}

}

export namespace cron {
	
	export class Change {
	    source: string;
	    op: string;
	    id: string;
	    schedule: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.op = source["op"];
	        this.id = source["id"];
	        this.schedule = source["schedule"];
	        this.command = source["command"];
	    }
	}
	export class Env {
	    source: string;
	    name: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new Env(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.name = source["name"];
	        this.value = source["value"];
	    }
	}
	export class Schedule {
	    raw: string;
	    reboot: boolean;
	    minute: number[];
	    hour: number[];
	    dom: number[];
	    month: number[];
	    dow: number[];
	    domAny: boolean;
	    dowAny: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Schedule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.raw = source["raw"];
	        this.reboot = source["reboot"];
	        this.minute = source["minute"];
	        this.hour = source["hour"];
	        this.dom = source["dom"];
	        this.month = source["month"];
	        this.dow = source["dow"];
	        this.domAny = source["domAny"];
	        this.dowAny = source["dowAny"];
	    }
	}
	export class Job {
	    id: string;
	    source: string;
	    line: number;
	    schedule: Schedule;
	    user?: string;
	    command: string;
	    enabled: boolean;
	    next: number[];
	    editable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Job(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.source = source["source"];
	        this.line = source["line"];
	        this.schedule = this.convertValues(source["schedule"], Schedule);
	        this.user = source["user"];
	        this.command = source["command"];
	        this.enabled = source["enabled"];
	        this.next = source["next"];
	        this.editable = source["editable"];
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
	export class Plan {
	    command: string;
	    sudo: string;
	    before: string;
	    after: string;
	    backup: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	        this.before = source["before"];
	        this.after = source["after"];
	        this.backup = source["backup"];
	        this.version = source["version"];
	    }
	}
	export class Preview {
	    schedule: Schedule;
	    next: number[];
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schedule = this.convertValues(source["schedule"], Schedule);
	        this.next = source["next"];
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
	export class Runs {
	    lines: string[];
	    restricted: boolean;
	    sudo: string;
	    askSudo: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Runs(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = source["lines"];
	        this.restricted = source["restricted"];
	        this.sudo = source["sudo"];
	        this.askSudo = source["askSudo"];
	    }
	}
	
	export class Table {
	    jobs: Job[];
	    env: Env[];
	    zone: string;
	    unreadable: string[];
	    version: string;
	    root: boolean;
	    rootVersion: string;
	    rootLocked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Table(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.jobs = this.convertValues(source["jobs"], Job);
	        this.env = this.convertValues(source["env"], Env);
	        this.zone = source["zone"];
	        this.unreadable = source["unreadable"];
	        this.version = source["version"];
	        this.root = source["root"];
	        this.rootVersion = source["rootVersion"];
	        this.rootLocked = source["rootLocked"];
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

export namespace database {
	
	export class CreateResult {
	    database: string;
	    user: string;
	    password: string;
	
	    static createFrom(source: any = {}) {
	        return new CreateResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.database = source["database"];
	        this.user = source["user"];
	        this.password = source["password"];
	    }
	}
	export class DB {
	    name: string;
	    size: number;
	    collections?: number;
	
	    static createFrom(source: any = {}) {
	        return new DB(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.collections = source["collections"];
	    }
	}
	export class Engine {
	    kind: string;
	    installed: boolean;
	    needsRoot: boolean;
	    askSudo?: boolean;
	    needsAuth?: boolean;
	    container?: boolean;
	    via?: string;
	    login?: string;
	    client: string;
	    dbs: DB[];
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Engine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.installed = source["installed"];
	        this.needsRoot = source["needsRoot"];
	        this.askSudo = source["askSudo"];
	        this.needsAuth = source["needsAuth"];
	        this.container = source["container"];
	        this.via = source["via"];
	        this.login = source["login"];
	        this.client = source["client"];
	        this.dbs = this.convertValues(source["dbs"], DB);
	        this.error = source["error"];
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
	export class ExportPreview {
	    text: string;
	    truncated?: boolean;
	    bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new ExportPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.truncated = source["truncated"];
	        this.bytes = source["bytes"];
	    }
	}
	export class SQLiteQuery {
	    sort?: string;
	    desc?: boolean;
	    column?: string;
	    contains?: string;
	
	    static createFrom(source: any = {}) {
	        return new SQLiteQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sort = source["sort"];
	        this.desc = source["desc"];
	        this.column = source["column"];
	        this.contains = source["contains"];
	    }
	}
	export class ExportRequest {
	    kind: string;
	    db: string;
	    schema?: string;
	    table: string;
	    view?: boolean;
	    format: string;
	    query: SQLiteQuery;
	
	    static createFrom(source: any = {}) {
	        return new ExportRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.db = source["db"];
	        this.schema = source["schema"];
	        this.table = source["table"];
	        this.view = source["view"];
	        this.format = source["format"];
	        this.query = this.convertValues(source["query"], SQLiteQuery);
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
	export class ExportResult {
	    path?: string;
	    rows: number;
	    bytes: number;
	    canceled?: boolean;
	    capped?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.rows = source["rows"];
	        this.bytes = source["bytes"];
	        this.canceled = source["canceled"];
	        this.capped = source["capped"];
	    }
	}
	export class SQLiteFile {
	    path: string;
	    size: number;
	    root: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SQLiteFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	        this.root = source["root"];
	    }
	}
	export class Running {
	    kind: string;
	    port: number;
	    bind?: string;
	    auth?: string;
	
	    static createFrom(source: any = {}) {
	        return new Running(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.port = source["port"];
	        this.bind = source["bind"];
	        this.auth = source["auth"];
	    }
	}
	export class Found {
	    running: Running[];
	    sqlite: SQLiteFile[];
	    sqlite3: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Found(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = this.convertValues(source["running"], Running);
	        this.sqlite = this.convertValues(source["sqlite"], SQLiteFile);
	        this.sqlite3 = source["sqlite3"];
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
	export class RestorePlan {
	    replaced: string[];
	    clash: string[];
	    added: string[];
	    kept: string[];
	
	    static createFrom(source: any = {}) {
	        return new RestorePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.replaced = source["replaced"];
	        this.clash = source["clash"];
	        this.added = source["added"];
	        this.kept = source["kept"];
	    }
	}
	
	export class SQLiteCell {
	    k: string;
	    v?: string;
	    cut?: boolean;
	    size?: number;
	
	    static createFrom(source: any = {}) {
	        return new SQLiteCell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.k = source["k"];
	        this.v = source["v"];
	        this.cut = source["cut"];
	        this.size = source["size"];
	    }
	}
	export class SQLiteColumn {
	    name: string;
	    type: string;
	    pk: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SQLiteColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.pk = source["pk"];
	    }
	}
	
	export class SQLiteTable {
	    name: string;
	    rows: number;
	
	    static createFrom(source: any = {}) {
	        return new SQLiteTable(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.rows = source["rows"];
	    }
	}
	export class SQLiteInfo {
	    path: string;
	    size: number;
	    journal: string;
	    tables: SQLiteTable[];
	    root: boolean;
	    backup: string;
	
	    static createFrom(source: any = {}) {
	        return new SQLiteInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	        this.journal = source["journal"];
	        this.tables = this.convertValues(source["tables"], SQLiteTable);
	        this.root = source["root"];
	        this.backup = source["backup"];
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
	
	export class SQLiteRows {
	    columns: SQLiteColumn[];
	    allColumns: number;
	    rows: SQLiteCell[][];
	    offset: number;
	    more: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SQLiteRows(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.columns = this.convertValues(source["columns"], SQLiteColumn);
	        this.allColumns = source["allColumns"];
	        this.rows = this.convertValues(source["rows"], SQLiteCell);
	        this.offset = source["offset"];
	        this.more = source["more"];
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
	
	export class Table {
	    schema?: string;
	    name: string;
	    view?: boolean;
	    rows: number;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Table(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schema = source["schema"];
	        this.name = source["name"];
	        this.view = source["view"];
	        this.rows = source["rows"];
	        this.size = source["size"];
	    }
	}

}

export namespace deploy {
	
	export class Step {
	    title: string;
	    command: string;
	    file?: string;
	
	    static createFrom(source: any = {}) {
	        return new Step(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.command = source["command"];
	        this.file = source["file"];
	    }
	}
	export class Plan {
	    steps: Step[];
	    line: string;
	    created: string[];
	    uninstall: string;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.steps = this.convertValues(source["steps"], Step);
	        this.line = source["line"];
	        this.created = source["created"];
	        this.uninstall = source["uninstall"];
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
	export class Unit {
	    name: string;
	    execStart: string;
	    user: string;
	    workingDir: string;
	    env: string[];
	    envFile: string;
	    restart: string;
	
	    static createFrom(source: any = {}) {
	        return new Unit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.execStart = source["execStart"];
	        this.user = source["user"];
	        this.workingDir = source["workingDir"];
	        this.env = source["env"];
	        this.envFile = source["envFile"];
	        this.restart = source["restart"];
	    }
	}
	export class Spec {
	    source: string;
	    repoURL: string;
	    branch: string;
	    image: string;
	    dir: string;
	    run: string;
	    port: number;
	    containerPort: number;
	    name: string;
	    unit: Unit;
	    domains: string[];
	    confD: boolean;
	    ssl: boolean;
	    redirect: boolean;
	    notify: string;
	
	    static createFrom(source: any = {}) {
	        return new Spec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.repoURL = source["repoURL"];
	        this.branch = source["branch"];
	        this.image = source["image"];
	        this.dir = source["dir"];
	        this.run = source["run"];
	        this.port = source["port"];
	        this.containerPort = source["containerPort"];
	        this.name = source["name"];
	        this.unit = this.convertValues(source["unit"], Unit);
	        this.domains = source["domains"];
	        this.confD = source["confD"];
	        this.ssl = source["ssl"];
	        this.redirect = source["redirect"];
	        this.notify = source["notify"];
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

export namespace diag {
	
	export class Finding {
	    file: string;
	    line: number;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new Finding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.line = source["line"];
	        this.text = source["text"];
	    }
	}
	export class Step {
	    id: string;
	    ok: boolean;
	    detail?: string;
	    ms: number;
	
	    static createFrom(source: any = {}) {
	        return new Step(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.ok = source["ok"];
	        this.detail = source["detail"];
	        this.ms = source["ms"];
	    }
	}
	export class Report {
	    verdict: string;
	    steps: Step[];
	    findings?: Finding[];
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.verdict = source["verdict"];
	        this.steps = this.convertValues(source["steps"], Step);
	        this.findings = this.convertValues(source["findings"], Finding);
	        this.text = source["text"];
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

export namespace disk {
	
	export class Cleanup {
	    id: string;
	    bytes: number;
	    count?: number;
	    command: string;
	    root: boolean;
	    sudoCommand?: string;
	    danger?: boolean;
	    listable?: boolean;
	    keeps?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Cleanup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.bytes = source["bytes"];
	        this.count = source["count"];
	        this.command = source["command"];
	        this.root = source["root"];
	        this.sudoCommand = source["sudoCommand"];
	        this.danger = source["danger"];
	        this.listable = source["listable"];
	        this.keeps = source["keeps"];
	    }
	}
	export class DeletedFile {
	    path: string;
	    size: number;
	    pid: number;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new DeletedFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	        this.pid = source["pid"];
	        this.command = source["command"];
	    }
	}
	export class Entry {
	    path: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	    }
	}
	export class Mount {
	    path: string;
	    total: number;
	    used: number;
	
	    static createFrom(source: any = {}) {
	        return new Mount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.total = source["total"];
	        this.used = source["used"];
	    }
	}
	export class Overview {
	    mount: Mount;
	    measured: number;
	    dirs: Entry[];
	    files: Entry[];
	    unreadable: string[];
	    deleted: DeletedFile[];
	    unmeasured: number;
	    root: boolean;
	    partial: boolean;
	    askSudo: boolean;
	    sudoScan?: string;
	    sudoMeasure: string;
	    skipped?: string;
	
	    static createFrom(source: any = {}) {
	        return new Overview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mount = this.convertValues(source["mount"], Mount);
	        this.measured = source["measured"];
	        this.dirs = this.convertValues(source["dirs"], Entry);
	        this.files = this.convertValues(source["files"], Entry);
	        this.unreadable = source["unreadable"];
	        this.deleted = this.convertValues(source["deleted"], DeletedFile);
	        this.unmeasured = source["unmeasured"];
	        this.root = source["root"];
	        this.partial = source["partial"];
	        this.askSudo = source["askSudo"];
	        this.sudoScan = source["sudoScan"];
	        this.sudoMeasure = source["sudoMeasure"];
	        this.skipped = source["skipped"];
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
	export class PreviewFile {
	    path: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new PreviewFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	    }
	}
	export class Preview {
	    files: PreviewFile[];
	    root: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = this.convertValues(source["files"], PreviewFile);
	        this.root = source["root"];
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
	
	export class SmartField {
	    name: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new SmartField(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	    }
	}
	export class SmartAttr {
	    id: number;
	    name: string;
	    value: number;
	    worst: number;
	    thresh: number;
	    type: string;
	    updated: string;
	    whenFailed: string;
	    raw: string;
	
	    static createFrom(source: any = {}) {
	        return new SmartAttr(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.value = source["value"];
	        this.worst = source["worst"];
	        this.thresh = source["thresh"];
	        this.type = source["type"];
	        this.updated = source["updated"];
	        this.whenFailed = source["whenFailed"];
	        this.raw = source["raw"];
	    }
	}
	export class SmartDisk {
	    device: string;
	    model?: string;
	    capacity?: number;
	    kind?: string;
	    passed?: boolean;
	    temp?: number;
	    asleep?: boolean;
	    attrs?: SmartAttr[];
	    nvme?: SmartField[];
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new SmartDisk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.device = source["device"];
	        this.model = source["model"];
	        this.capacity = source["capacity"];
	        this.kind = source["kind"];
	        this.passed = source["passed"];
	        this.temp = source["temp"];
	        this.asleep = source["asleep"];
	        this.attrs = this.convertValues(source["attrs"], SmartAttr);
	        this.nvme = this.convertValues(source["nvme"], SmartField);
	        this.error = source["error"];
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
	export class Smart {
	    installed: boolean;
	    needsRoot?: boolean;
	    askSudo?: boolean;
	    sudoCommand?: string;
	    disks: SmartDisk[];
	
	    static createFrom(source: any = {}) {
	        return new Smart(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.needsRoot = source["needsRoot"];
	        this.askSudo = source["askSudo"];
	        this.sudoCommand = source["sudoCommand"];
	        this.disks = this.convertValues(source["disks"], SmartDisk);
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
	
	
	
	export class TruncatePlan {
	    command: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new TruncatePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}
	export class Usage {
	    dir: string;
	    size: number;
	    entries: Entry[];
	    partial: boolean;
	    root?: boolean;
	    unreadable: string[];
	
	    static createFrom(source: any = {}) {
	        return new Usage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.size = source["size"];
	        this.entries = this.convertValues(source["entries"], Entry);
	        this.partial = source["partial"];
	        this.root = source["root"];
	        this.unreadable = source["unreadable"];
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

export namespace docker {
	
	export class Container {
	    id: string;
	    name: string;
	    image: string;
	    state: string;
	    status: string;
	    ports: string;
	    command: string;
	    created: string;
	    runningFor: string;
	    project?: string;
	    service?: string;
	    projectDir?: string;
	    projectFile?: string;
	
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
	        this.ports = source["ports"];
	        this.command = source["command"];
	        this.created = source["created"];
	        this.runningFor = source["runningFor"];
	        this.project = source["project"];
	        this.service = source["service"];
	        this.projectDir = source["projectDir"];
	        this.projectFile = source["projectFile"];
	    }
	}
	export class ContainerMount {
	    container: string;
	    project?: string;
	    type: string;
	    name?: string;
	    source: string;
	    dest: string;
	
	    static createFrom(source: any = {}) {
	        return new ContainerMount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.container = source["container"];
	        this.project = source["project"];
	        this.type = source["type"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.dest = source["dest"];
	    }
	}
	export class Detail {
	    name: string;
	    image: string;
	    state: string;
	    exitCode: number;
	    error: string;
	    oomKilled: boolean;
	    health: string;
	    healthTest: string[];
	    healthOutput: string;
	    healthFails: number;
	    startedAt: string;
	    restarts: number;
	    policy: string;
	    ports: string[];
	    mounts: string[];
	    json: string;
	
	    static createFrom(source: any = {}) {
	        return new Detail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.image = source["image"];
	        this.state = source["state"];
	        this.exitCode = source["exitCode"];
	        this.error = source["error"];
	        this.oomKilled = source["oomKilled"];
	        this.health = source["health"];
	        this.healthTest = source["healthTest"];
	        this.healthOutput = source["healthOutput"];
	        this.healthFails = source["healthFails"];
	        this.startedAt = source["startedAt"];
	        this.restarts = source["restarts"];
	        this.policy = source["policy"];
	        this.ports = source["ports"];
	        this.mounts = source["mounts"];
	        this.json = source["json"];
	    }
	}
	export class DiskUse {
	    version: string;
	    rootDir: string;
	    mounts: ContainerMount[];
	
	    static createFrom(source: any = {}) {
	        return new DiskUse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.rootDir = source["rootDir"];
	        this.mounts = this.convertValues(source["mounts"], ContainerMount);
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
	export class Image {
	    id: string;
	    repository: string;
	    tag: string;
	    created: string;
	    createdSince: string;
	    size: number;
	    containers: number;
	    dangling: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Image(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.repository = source["repository"];
	        this.tag = source["tag"];
	        this.created = source["created"];
	        this.createdSince = source["createdSince"];
	        this.size = source["size"];
	        this.containers = source["containers"];
	        this.dangling = source["dangling"];
	    }
	}
	export class Layer {
	    createdBy: string;
	    size: number;
	    comment?: string;
	
	    static createFrom(source: any = {}) {
	        return new Layer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.createdBy = source["createdBy"];
	        this.size = source["size"];
	        this.comment = source["comment"];
	    }
	}
	export class ImageDetail {
	    layers: Layer[];
	    architecture: string;
	    os: string;
	    entrypoint: string[];
	    cmd: string[];
	    workingDir: string;
	    user: string;
	    env: string[];
	    exposedPorts: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImageDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.layers = this.convertValues(source["layers"], Layer);
	        this.architecture = source["architecture"];
	        this.os = source["os"];
	        this.entrypoint = source["entrypoint"];
	        this.cmd = source["cmd"];
	        this.workingDir = source["workingDir"];
	        this.user = source["user"];
	        this.env = source["env"];
	        this.exposedPorts = source["exposedPorts"];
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
	export class ImagePlan {
	    ref: string;
	    command: string;
	    run: string;
	
	    static createFrom(source: any = {}) {
	        return new ImagePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ref = source["ref"];
	        this.command = source["command"];
	        this.run = source["run"];
	    }
	}
	
	export class LogLine {
	    time: string;
	    text: string;
	    stderr: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LogLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.text = source["text"];
	        this.stderr = source["stderr"];
	    }
	}
	export class Logs {
	    lines: LogLine[];
	
	    static createFrom(source: any = {}) {
	        return new Logs(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = this.convertValues(source["lines"], LogLine);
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
	export class Mount {
	    source: string;
	    target: string;
	    readOnly: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Mount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.target = source["target"];
	        this.readOnly = source["readOnly"];
	    }
	}
	export class Plan {
	    name: string;
	    action: string;
	    command: string;
	    confirm: boolean;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.action = source["action"];
	        this.command = source["command"];
	        this.confirm = source["confirm"];
	        this.sudo = source["sudo"];
	    }
	}
	export class PortMap {
	    host: string;
	    hostPort: number;
	    containerPort: number;
	    udp: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PortMap(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.hostPort = source["hostPort"];
	        this.containerPort = source["containerPort"];
	        this.udp = source["udp"];
	    }
	}
	export class RunPlan {
	    command: string;
	    public: string[];
	
	    static createFrom(source: any = {}) {
	        return new RunPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.public = source["public"];
	    }
	}
	export class RunSpec {
	    name: string;
	    image: string;
	    ports: PortMap[];
	    env: string[];
	    envFile: string;
	    mounts: Mount[];
	    restart: string;
	    network: string;
	    args: string[];
	
	    static createFrom(source: any = {}) {
	        return new RunSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.image = source["image"];
	        this.ports = this.convertValues(source["ports"], PortMap);
	        this.env = source["env"];
	        this.envFile = source["envFile"];
	        this.mounts = this.convertValues(source["mounts"], Mount);
	        this.restart = source["restart"];
	        this.network = source["network"];
	        this.args = source["args"];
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
	export class Runtime {
	    bin: string;
	    podman: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Runtime(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bin = source["bin"];
	        this.podman = source["podman"];
	    }
	}
	export class Runtimes {
	    available: Runtime[];
	    current: Runtime;
	
	    static createFrom(source: any = {}) {
	        return new Runtimes(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = this.convertValues(source["available"], Runtime);
	        this.current = this.convertValues(source["current"], Runtime);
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
	export class StackIcon {
	    icon?: string;
	    tech?: string;
	
	    static createFrom(source: any = {}) {
	        return new StackIcon(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.icon = source["icon"];
	        this.tech = source["tech"];
	    }
	}
	export class StackPlan {
	    path: string;
	    content: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new StackPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.content = source["content"];
	        this.command = source["command"];
	    }
	}
	export class Stats {
	    id: string;
	    cpu: number;
	    memUsed: number;
	    memLimit: number;
	    pids: number;
	
	    static createFrom(source: any = {}) {
	        return new Stats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.cpu = source["cpu"];
	        this.memUsed = source["memUsed"];
	        this.memLimit = source["memLimit"];
	        this.pids = source["pids"];
	    }
	}
	export class Volume {
	    name: string;
	    driver: string;
	    mountpoint: string;
	    created: string;
	    size: number;
	    containers: number;
	    anonymous: boolean;
	    project?: string;
	
	    static createFrom(source: any = {}) {
	        return new Volume(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.driver = source["driver"];
	        this.mountpoint = source["mountpoint"];
	        this.created = source["created"];
	        this.size = source["size"];
	        this.containers = source["containers"];
	        this.anonymous = source["anonymous"];
	        this.project = source["project"];
	    }
	}
	export class VolumePlan {
	    name: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new VolumePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.command = source["command"];
	    }
	}

}

export namespace engine {
	
	export class Deletion {
	    id: string;
	    type: string;
	    localId: string;
	    name: string;
	    version?: number;
	
	    static createFrom(source: any = {}) {
	        return new Deletion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.type = source["type"];
	        this.localId = source["localId"];
	        this.name = source["name"];
	        this.version = source["version"];
	    }
	}
	export class Held {
	    incoming?: Deletion[];
	    outgoing?: Deletion[];
	    fingerprint?: string;
	
	    static createFrom(source: any = {}) {
	        return new Held(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.incoming = this.convertValues(source["incoming"], Deletion);
	        this.outgoing = this.convertValues(source["outgoing"], Deletion);
	        this.fingerprint = source["fingerprint"];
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
	export class HistoryItem {
	    id: string;
	    type: string;
	    localId: string;
	    name: string;
	    side: string;
	    updatedAt: string;
	    lostAt: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.type = source["type"];
	        this.localId = source["localId"];
	        this.name = source["name"];
	        this.side = source["side"];
	        this.updatedAt = source["updatedAt"];
	        this.lostAt = source["lostAt"];
	    }
	}
	export class SentItem {
	    id: string;
	    baseVersion: number;
	    version?: number;
	    size: number;
	    deleted?: boolean;
	    ciphertext: string;
	    nonce: string;
	
	    static createFrom(source: any = {}) {
	        return new SentItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.baseVersion = source["baseVersion"];
	        this.version = source["version"];
	        this.size = source["size"];
	        this.deleted = source["deleted"];
	        this.ciphertext = source["ciphertext"];
	        this.nonce = source["nonce"];
	    }
	}
	export class SentBatch {
	    opId: string;
	    at: string;
	    epoch: number;
	    records: SentItem[];
	
	    static createFrom(source: any = {}) {
	        return new SentBatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.opId = source["opId"];
	        this.at = source["at"];
	        this.epoch = source["epoch"];
	        this.records = this.convertValues(source["records"], SentItem);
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
	export class OutboxPlain {
	    type: string;
	    name: string;
	    data?: string;
	
	    static createFrom(source: any = {}) {
	        return new OutboxPlain(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.name = source["name"];
	        this.data = source["data"];
	    }
	}
	export class OutboxItem {
	    id: string;
	    baseVersion: number;
	    version?: number;
	    size: number;
	    deleted?: boolean;
	    ciphertext: string;
	    nonce: string;
	    plain: OutboxPlain;
	
	    static createFrom(source: any = {}) {
	        return new OutboxItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.baseVersion = source["baseVersion"];
	        this.version = source["version"];
	        this.size = source["size"];
	        this.deleted = source["deleted"];
	        this.ciphertext = source["ciphertext"];
	        this.nonce = source["nonce"];
	        this.plain = this.convertValues(source["plain"], OutboxPlain);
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
	export class Outbox {
	    pending: OutboxItem[];
	    batch: string;
	    last?: SentBatch;
	
	    static createFrom(source: any = {}) {
	        return new Outbox(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pending = this.convertValues(source["pending"], OutboxItem);
	        this.batch = source["batch"];
	        this.last = this.convertValues(source["last"], SentBatch);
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
	
	
	
	
	export class Status {
	    state: string;
	    lastSync?: string;
	    failures?: number;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.lastSync = source["lastSync"];
	        this.failures = source["failures"];
	    }
	}

}

export namespace fleet {
	
	export class Check {
	    destructive: boolean;
	    typed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Check(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.destructive = source["destructive"];
	        this.typed = source["typed"];
	    }
	}
	export class Item {
	    serverID: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serverID = source["serverID"];
	        this.command = source["command"];
	    }
	}
	export class Job {
	    runID: string;
	    serverID: string;
	    state: string;
	    termID?: string;
	    exit: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Job(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.runID = source["runID"];
	        this.serverID = source["serverID"];
	        this.state = source["state"];
	        this.termID = source["termID"];
	        this.exit = source["exit"];
	        this.error = source["error"];
	    }
	}
	export class Skip {
	    serverID: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new Skip(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serverID = source["serverID"];
	        this.reason = source["reason"];
	    }
	}
	export class Update {
	    items: Item[];
	    skipped: Skip[];
	
	    static createFrom(source: any = {}) {
	        return new Update(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Item);
	        this.skipped = this.convertValues(source["skipped"], Skip);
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

export namespace fs {
	
	export class Access {
	    writable: boolean;
	    sudoEdit: string;
	
	    static createFrom(source: any = {}) {
	        return new Access(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.writable = source["writable"];
	        this.sudoEdit = source["sudoEdit"];
	    }
	}
	export class Account {
	    name: string;
	    id: number;
	
	    static createFrom(source: any = {}) {
	        return new Account(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.id = source["id"];
	    }
	}
	export class Accounts {
	    users: Account[];
	    groups: Account[];
	
	    static createFrom(source: any = {}) {
	        return new Accounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.users = this.convertValues(source["users"], Account);
	        this.groups = this.convertValues(source["groups"], Account);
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
	export class CompressPlan {
	    output: string;
	    command: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new CompressPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.output = source["output"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}
	export class Entry {
	    name: string;
	    path: string;
	    kind: string;
	    dir: boolean;
	    target?: string;
	    size: number;
	    mode: string;
	    perm: number;
	    modTime: number;
	    uid: number;
	    gid: number;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.dir = source["dir"];
	        this.target = source["target"];
	        this.size = source["size"];
	        this.mode = source["mode"];
	        this.perm = source["perm"];
	        this.modTime = source["modTime"];
	        this.uid = source["uid"];
	        this.gid = source["gid"];
	    }
	}
	export class Expect {
	    modTime: number;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Expect(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.modTime = source["modTime"];
	        this.size = source["size"];
	    }
	}
	export class File {
	    name: string;
	    path: string;
	    kind: string;
	    dir: boolean;
	    target?: string;
	    size: number;
	    mode: string;
	    perm: number;
	    modTime: number;
	    uid: number;
	    gid: number;
	    data: number[];
	
	    static createFrom(source: any = {}) {
	        return new File(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.dir = source["dir"];
	        this.target = source["target"];
	        this.size = source["size"];
	        this.mode = source["mode"];
	        this.perm = source["perm"];
	        this.modTime = source["modTime"];
	        this.uid = source["uid"];
	        this.gid = source["gid"];
	        this.data = source["data"];
	    }
	}
	export class FolderSize {
	    path: string;
	    size: number;
	    atLeast: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FolderSize(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	        this.atLeast = source["atLeast"];
	    }
	}
	export class FolderSizes {
	    folders: FolderSize[];
	    locked: string[];
	    partial: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FolderSizes(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.folders = this.convertValues(source["folders"], FolderSize);
	        this.locked = source["locked"];
	        this.partial = source["partial"];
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
	export class MovePlan {
	    dest: string;
	    conflicts: string[];
	
	    static createFrom(source: any = {}) {
	        return new MovePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dest = source["dest"];
	        this.conflicts = source["conflicts"];
	    }
	}
	export class PermPlan {
	    items: Entry[];
	    command: string;
	    sudo: string;
	    ssh: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PermPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Entry);
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	        this.ssh = source["ssh"];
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
	export class PermRequest {
	    paths: string[];
	    mode: number;
	    owner: string;
	    group: string;
	
	    static createFrom(source: any = {}) {
	        return new PermRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.paths = source["paths"];
	        this.mode = source["mode"];
	        this.owner = source["owner"];
	        this.group = source["group"];
	    }
	}
	export class RemovePlan {
	    name: string;
	    path: string;
	    kind: string;
	    dir: boolean;
	    target?: string;
	    size: number;
	    mode: string;
	    perm: number;
	    modTime: number;
	    uid: number;
	    gid: number;
	    nonEmpty: boolean;
	    command: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new RemovePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.dir = source["dir"];
	        this.target = source["target"];
	        this.size = source["size"];
	        this.mode = source["mode"];
	        this.perm = source["perm"];
	        this.modTime = source["modTime"];
	        this.uid = source["uid"];
	        this.gid = source["gid"];
	        this.nonEmpty = source["nonEmpty"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}
	export class RootReadPlan {
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new RootReadPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sudo = source["sudo"];
	    }
	}
	export class RootSavePlan {
	    command: string;
	    sudo: string;
	    target: string;
	    backup?: string;
	
	    static createFrom(source: any = {}) {
	        return new RootSavePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	        this.target = source["target"];
	        this.backup = source["backup"];
	    }
	}
	export class SaveOptions {
	    backup: boolean;
	    expect?: Expect;
	
	    static createFrom(source: any = {}) {
	        return new SaveOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.backup = source["backup"];
	        this.expect = this.convertValues(source["expect"], Expect);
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
	export class SaveResult {
	    entry: Entry;
	    backup?: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entry = this.convertValues(source["entry"], Entry);
	        this.backup = source["backup"];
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
	export class SearchHit {
	    path: string;
	    line?: number;
	    text?: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchHit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.line = source["line"];
	        this.text = source["text"];
	    }
	}
	export class SearchQuery {
	    dir: string;
	    query: string;
	    mode: string;
	    matchCase: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SearchQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.query = source["query"];
	        this.mode = source["mode"];
	        this.matchCase = source["matchCase"];
	    }
	}
	export class SearchResult {
	    hits: SearchHit[];
	    truncated: boolean;
	    denied: number;
	    timedOut: boolean;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hits = this.convertValues(source["hits"], SearchHit);
	        this.truncated = source["truncated"];
	        this.denied = source["denied"];
	        this.timedOut = source["timedOut"];
	        this.command = source["command"];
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

export namespace git {
	
	export class ActionsSecret {
	    name: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new ActionsSecret(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	    }
	}
	export class ActionsPlan {
	    repo: string;
	    secrets: ActionsSecret[];
	    addCommand: string;
	    authorizedLine: string;
	    workflow: string;
	    workflowPath: string;
	    workflowExists: boolean;
	    sudo: boolean;
	    secretsURL: string;
	
	    static createFrom(source: any = {}) {
	        return new ActionsPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repo = source["repo"];
	        this.secrets = this.convertValues(source["secrets"], ActionsSecret);
	        this.addCommand = source["addCommand"];
	        this.authorizedLine = source["authorizedLine"];
	        this.workflow = source["workflow"];
	        this.workflowPath = source["workflowPath"];
	        this.workflowExists = source["workflowExists"];
	        this.sudo = source["sudo"];
	        this.secretsURL = source["secretsURL"];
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
	
	export class AppRunner {
	    name: string;
	    command: string;
	    sudo: boolean;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new AppRunner(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	        this.kind = source["kind"];
	    }
	}
	export class Branch {
	    name: string;
	    remote: boolean;
	    current: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Branch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.remote = source["remote"];
	        this.current = source["current"];
	    }
	}
	export class Change {
	    path: string;
	    origPath: string;
	    index: string;
	    worktree: string;
	    conflict: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.origPath = source["origPath"];
	        this.index = source["index"];
	        this.worktree = source["worktree"];
	        this.conflict = source["conflict"];
	    }
	}
	export class ClonePlan {
	    command: string;
	    ssh: boolean;
	    host: string;
	    pinned: boolean;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new ClonePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.ssh = source["ssh"];
	        this.host = source["host"];
	        this.pinned = source["pinned"];
	        this.name = source["name"];
	    }
	}
	export class CloneSpec {
	    url: string;
	    dir: string;
	    branch: string;
	
	    static createFrom(source: any = {}) {
	        return new CloneSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.dir = source["dir"];
	        this.branch = source["branch"];
	    }
	}
	export class Ref {
	    name: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new Ref(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	    }
	}
	export class Commit {
	    hash: string;
	    short: string;
	    author: string;
	    time: number;
	    subject: string;
	    email?: string;
	    parents: string[];
	    refs: Ref[];
	
	    static createFrom(source: any = {}) {
	        return new Commit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.short = source["short"];
	        this.author = source["author"];
	        this.time = source["time"];
	        this.subject = source["subject"];
	        this.email = source["email"];
	        this.parents = source["parents"];
	        this.refs = this.convertValues(source["refs"], Ref);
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
	export class Deploy {
	    line: string;
	    nonce: string;
	    steps: string[];
	    sudo: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Deploy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.nonce = source["nonce"];
	        this.steps = source["steps"];
	        this.sudo = source["sudo"];
	    }
	}
	export class Option {
	    name: string;
	    command: string;
	    sudo: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Option(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}
	export class DeployInfo {
	    pull: Option;
	    install?: Option;
	    builds: Option[];
	    runners: AppRunner[];
	    compose: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DeployInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pull = this.convertValues(source["pull"], Option);
	        this.install = this.convertValues(source["install"], Option);
	        this.builds = this.convertValues(source["builds"], Option);
	        this.runners = this.convertValues(source["runners"], AppRunner);
	        this.compose = source["compose"];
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
	export class Diff {
	    text: string;
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Diff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.truncated = source["truncated"];
	    }
	}
	export class DiffRequest {
	    dir: string;
	    commit: string;
	    file: string;
	    untracked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DiffRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.commit = source["commit"];
	        this.file = source["file"];
	        this.untracked = source["untracked"];
	    }
	}
	export class HostLogin {
	    host: string;
	    state: string;
	    account: string;
	    deploy: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HostLogin(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.state = source["state"];
	        this.account = source["account"];
	        this.deploy = source["deploy"];
	    }
	}
	export class SSHKey {
	    type: string;
	    bits: number;
	    fingerprint: string;
	    comment: string;
	
	    static createFrom(source: any = {}) {
	        return new SSHKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.bits = source["bits"];
	        this.fingerprint = source["fingerprint"];
	        this.comment = source["comment"];
	    }
	}
	export class Identity {
	    user: string;
	    home: string;
	    host: string;
	    gitName: string;
	    gitEmail: string;
	    helper: string;
	    keys: SSHKey[];
	    hosts: HostLogin[];
	
	    static createFrom(source: any = {}) {
	        return new Identity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.user = source["user"];
	        this.home = source["home"];
	        this.host = source["host"];
	        this.gitName = source["gitName"];
	        this.gitEmail = source["gitEmail"];
	        this.helper = source["helper"];
	        this.keys = this.convertValues(source["keys"], SSHKey);
	        this.hosts = this.convertValues(source["hosts"], HostLogin);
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
	
	export class Plan {
	    command: string;
	    dirty: number;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.dirty = source["dirty"];
	    }
	}
	
	export class Repo {
	    path: string;
	    name: string;
	    host: string;
	    owner: string;
	
	    static createFrom(source: any = {}) {
	        return new Repo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.owner = source["owner"];
	    }
	}
	export class Result {
	    output: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.output = source["output"];
	        this.error = source["error"];
	    }
	}
	
	export class Status {
	    branch: string;
	    upstream: string;
	    ahead: number;
	    behind: number;
	    last?: Commit;
	    changes: Change[];
	    truncated: boolean;
	    install: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.branch = source["branch"];
	        this.upstream = source["upstream"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	        this.last = this.convertValues(source["last"], Commit);
	        this.changes = this.convertValues(source["changes"], Change);
	        this.truncated = source["truncated"];
	        this.install = source["install"];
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
	export class Step {
	    label: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new Step(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.command = source["command"];
	    }
	}

}

export namespace keybindings {
	
	export class SyntaxError {
	    line: number;
	    column: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new SyntaxError(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.column = source["column"];
	        this.message = source["message"];
	    }
	}
	export class File {
	    text: string;
	    exists: boolean;
	    error?: SyntaxError;
	
	    static createFrom(source: any = {}) {
	        return new File(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.exists = source["exists"];
	        this.error = this.convertValues(source["error"], SyntaxError);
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

export namespace keyx {
	
	export class Receiving {
	    id: string;
	    digits: string;
	    computer: string;
	
	    static createFrom(source: any = {}) {
	        return new Receiving(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.digits = source["digits"];
	        this.computer = source["computer"];
	    }
	}
	export class Started {
	    id: string;
	    code: string;
	    expires: number;
	
	    static createFrom(source: any = {}) {
	        return new Started(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.code = source["code"];
	        this.expires = source["expires"];
	    }
	}
	export class Uploading {
	    id: string;
	    computer: string;
	
	    static createFrom(source: any = {}) {
	        return new Uploading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.computer = source["computer"];
	    }
	}

}

export namespace link {
	
	export class Entry {
	    type: string;
	    localId: string;
	    name: string;
	    host?: string;
	    newer?: string;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.localId = source["localId"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.newer = source["newer"];
	        this.note = source["note"];
	    }
	}
	export class Pair {
	    here: Entry;
	    account: Entry;
	
	    static createFrom(source: any = {}) {
	        return new Pair(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.here = this.convertValues(source["here"], Entry);
	        this.account = this.convertValues(source["account"], Entry);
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
	export class Preview {
	    account: string;
	    email?: string;
	    previousAccount?: string;
	    previousEmail?: string;
	    upload: Entry[];
	    add: Entry[];
	    same: Entry[];
	    differ: Entry[];
	    pairs: Pair[];
	    kept: Entry[];
	    unreadable: number;
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.account = source["account"];
	        this.email = source["email"];
	        this.previousAccount = source["previousAccount"];
	        this.previousEmail = source["previousEmail"];
	        this.upload = this.convertValues(source["upload"], Entry);
	        this.add = this.convertValues(source["add"], Entry);
	        this.same = this.convertValues(source["same"], Entry);
	        this.differ = this.convertValues(source["differ"], Entry);
	        this.pairs = this.convertValues(source["pairs"], Pair);
	        this.kept = this.convertValues(source["kept"], Entry);
	        this.unreadable = source["unreadable"];
	        this.fingerprint = source["fingerprint"];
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
	export class RestoreItem {
	    id: string;
	    name: string;
	    host: string;
	    hasSecrets?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RestoreItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.hasSecrets = source["hasSecrets"];
	    }
	}
	export class RestorePlan {
	    stamp: string;
	    remove: RestoreItem[];
	    add: RestoreItem[];
	    change: RestoreItem[];
	    settings: string[];
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new RestorePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stamp = source["stamp"];
	        this.remove = this.convertValues(source["remove"], RestoreItem);
	        this.add = this.convertValues(source["add"], RestoreItem);
	        this.change = this.convertValues(source["change"], RestoreItem);
	        this.settings = source["settings"];
	        this.fingerprint = source["fingerprint"];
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
	export class Result {
	    uploaded: number;
	    added: number;
	    updated: number;
	    joined: number;
	    notJoined: Pair[];
	    backup: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uploaded = source["uploaded"];
	        this.added = source["added"];
	        this.updated = source["updated"];
	        this.joined = source["joined"];
	        this.notJoined = this.convertValues(source["notJoined"], Pair);
	        this.backup = source["backup"];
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

export namespace lock {
	
	export class State {
	    enabled: boolean;
	    locked: boolean;
	    biometric: boolean;
	    retryAt: number;
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.locked = source["locked"];
	        this.biometric = source["biometric"];
	        this.retryAt = source["retryAt"];
	    }
	}

}

export namespace logs {
	
	export class Line {
	    number: number;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new Line(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.number = source["number"];
	        this.text = source["text"];
	    }
	}
	export class Around {
	    lines: Line[];
	    eof: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Around(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = this.convertValues(source["lines"], Line);
	        this.eof = source["eof"];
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
	
	export class SearchQuery {
	    query: string;
	    matchCase: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SearchQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.query = source["query"];
	        this.matchCase = source["matchCase"];
	    }
	}
	export class SearchResult {
	    lines: Line[];
	    truncated: boolean;
	    timedOut: boolean;
	    restricted: boolean;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = this.convertValues(source["lines"], Line);
	        this.truncated = source["truncated"];
	        this.timedOut = source["timedOut"];
	        this.restricted = source["restricted"];
	        this.command = source["command"];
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
	export class Source {
	    kind: string;
	    target: string;
	
	    static createFrom(source: any = {}) {
	        return new Source(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.target = source["target"];
	    }
	}
	export class Started {
	    streamID: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new Started(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.streamID = source["streamID"];
	        this.sudo = source["sudo"];
	    }
	}

}

export namespace mcp {
	
	export class Status {
	    enabled: boolean;
	    servers: string[];
	    running: boolean;
	    busy: boolean;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.servers = source["servers"];
	        this.running = source["running"];
	        this.busy = source["busy"];
	        this.command = source["command"];
	    }
	}

}

export namespace nginx {
	
	export class Cert {
	    path: string;
	    notAfter: number;
	    names: string[];
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Cert(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.notAfter = source["notAfter"];
	        this.names = source["names"];
	        this.error = source["error"];
	    }
	}
	export class Server {
	    names: string[];
	    listen: string[];
	    root?: string;
	    ssl: boolean;
	    certs: string[];
	    proxyPass: string[];
	    line: number;
	
	    static createFrom(source: any = {}) {
	        return new Server(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.names = source["names"];
	        this.listen = source["listen"];
	        this.root = source["root"];
	        this.ssl = source["ssl"];
	        this.certs = source["certs"];
	        this.proxyPass = source["proxyPass"];
	        this.line = source["line"];
	    }
	}
	export class Site {
	    name: string;
	    path: string;
	    kind: string;
	    enabled: boolean;
	    toggleable: boolean;
	    servers: Server[];
	    upstreams: string[];
	    certs: Cert[];
	    error?: string;
	    hostPath?: string;
	    fileMount?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Site(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.enabled = source["enabled"];
	        this.toggleable = source["toggleable"];
	        this.servers = this.convertValues(source["servers"], Server);
	        this.upstreams = source["upstreams"];
	        this.certs = this.convertValues(source["certs"], Cert);
	        this.error = source["error"];
	        this.hostPath = source["hostPath"];
	        this.fileMount = source["fileMount"];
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
	export class ContainerConfig {
	    container: string;
	    image: string;
	    managed: boolean;
	    sites: Site[];
	    test: string;
	    reload: string;
	
	    static createFrom(source: any = {}) {
	        return new ContainerConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.container = source["container"];
	        this.image = source["image"];
	        this.managed = source["managed"];
	        this.sites = this.convertValues(source["sites"], Site);
	        this.test = source["test"];
	        this.reload = source["reload"];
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
	export class CreatePlan {
	    name: string;
	    path: string;
	    config: string;
	    command: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new CreatePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.config = source["config"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}
	export class Issue {
	    level: string;
	    message: string;
	    file?: string;
	    line?: number;
	    hostPath?: string;
	
	    static createFrom(source: any = {}) {
	        return new Issue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.message = source["message"];
	        this.file = source["file"];
	        this.line = source["line"];
	        this.hostPath = source["hostPath"];
	    }
	}
	export class TestResult {
	    ok: boolean;
	    needsRoot: boolean;
	    issues: Issue[];
	    output: string;
	
	    static createFrom(source: any = {}) {
	        return new TestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.needsRoot = source["needsRoot"];
	        this.issues = this.convertValues(source["issues"], Issue);
	        this.output = source["output"];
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
	export class CreateResult {
	    created: boolean;
	    test?: TestResult;
	    needsRoot: boolean;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new CreateResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.created = source["created"];
	        this.test = this.convertValues(source["test"], TestResult);
	        this.needsRoot = source["needsRoot"];
	        this.sudo = source["sudo"];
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
	export class DNSCheck {
	    name: string;
	    ips: string[];
	    ok: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new DNSCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.ips = source["ips"];
	        this.ok = source["ok"];
	        this.error = source["error"];
	    }
	}
	export class EditPlan {
	    path: string;
	    backup: string;
	    before: string;
	    after: string;
	    command: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new EditPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.backup = source["backup"];
	        this.before = source["before"];
	        this.after = source["after"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}
	
	export class NewSite {
	    names: string[];
	    type: string;
	    root: string;
	    upstream: string;
	    websocket: boolean;
	    phpSocket: string;
	
	    static createFrom(source: any = {}) {
	        return new NewSite(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.names = source["names"];
	        this.type = source["type"];
	        this.root = source["root"];
	        this.upstream = source["upstream"];
	        this.websocket = source["websocket"];
	        this.phpSocket = source["phpSocket"];
	    }
	}
	export class ReloadResult {
	    test: TestResult;
	    reloaded: boolean;
	    needsRoot: boolean;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new ReloadResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.test = this.convertValues(source["test"], TestResult);
	        this.reloaded = source["reloaded"];
	        this.needsRoot = source["needsRoot"];
	        this.sudo = source["sudo"];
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
	export class RemovePlan {
	    path: string;
	    name: string;
	    enabled: boolean;
	    certs: string[];
	    withCerts: boolean;
	    sharedCerts: string[];
	    command: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new RemovePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.enabled = source["enabled"];
	        this.certs = source["certs"];
	        this.withCerts = source["withCerts"];
	        this.sharedCerts = source["sharedCerts"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}
	export class Renew {
	    certbot: boolean;
	    state: string;
	    timer?: string;
	    next?: string;
	    cron?: string;
	    enable?: string;
	    dryRun: string;
	
	    static createFrom(source: any = {}) {
	        return new Renew(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.certbot = source["certbot"];
	        this.state = source["state"];
	        this.timer = source["timer"];
	        this.next = source["next"];
	        this.cron = source["cron"];
	        this.enable = source["enable"];
	        this.dryRun = source["dryRun"];
	    }
	}
	export class SSLPlan {
	    names: string[];
	    skipped: string[];
	    serverIPs: string[];
	    dns: DNSCheck[];
	    redirect: boolean;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new SSLPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.names = source["names"];
	        this.skipped = source["skipped"];
	        this.serverIPs = source["serverIPs"];
	        this.dns = this.convertValues(source["dns"], DNSCheck);
	        this.redirect = source["redirect"];
	        this.sudo = source["sudo"];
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
	
	
	export class SiteEdit {
	    addNames: string[];
	    upstream: string;
	    gzip: string;
	    maxBody: string;
	
	    static createFrom(source: any = {}) {
	        return new SiteEdit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.addNames = source["addNames"];
	        this.upstream = source["upstream"];
	        this.gzip = source["gzip"];
	        this.maxBody = source["maxBody"];
	    }
	}
	export class SiteOptions {
	    confD: boolean;
	    phpSockets: string[];
	
	    static createFrom(source: any = {}) {
	        return new SiteOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.confD = source["confD"];
	        this.phpSockets = source["phpSockets"];
	    }
	}
	
	export class TogglePlan {
	    name: string;
	    enable: boolean;
	    command: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new TogglePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.enable = source["enable"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}

}

export namespace notify {
	
	export class Channel {
	    name: string;
	    kind: string;
	    fields: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Channel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.fields = source["fields"];
	    }
	}
	export class CopyResult {
	    server: string;
	    name: string;
	    error?: string;
	    code?: string;
	
	    static createFrom(source: any = {}) {
	        return new CopyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.server = source["server"];
	        this.name = source["name"];
	        this.error = source["error"];
	        this.code = source["code"];
	    }
	}
	export class Plan {
	    files: string[];
	    folders: string[];
	    kept: string[];
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = source["files"];
	        this.folders = source["folders"];
	        this.kept = source["kept"];
	    }
	}
	export class Status {
	    script: string;
	    installed: boolean;
	    version: number;
	    current: boolean;
	    channels: Channel[];
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.script = source["script"];
	        this.installed = source["installed"];
	        this.version = source["version"];
	        this.current = source["current"];
	        this.channels = this.convertValues(source["channels"], Channel);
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

export namespace ollama {
	
	export class ChatMessage {
	    role: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new ChatMessage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.role = source["role"];
	        this.content = source["content"];
	    }
	}
	export class Instance {
	    id: string;
	    name: string;
	    source: string;
	    host: string;
	    port: number;
	    version?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Instance(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.source = source["source"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.version = source["version"];
	        this.error = source["error"];
	    }
	}
	export class Found {
	    instances: Instance[];
	    docker: string;
	
	    static createFrom(source: any = {}) {
	        return new Found(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.instances = this.convertValues(source["instances"], Instance);
	        this.docker = source["docker"];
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
	
	export class Model {
	    name: string;
	    size: number;
	    modified: string;
	    family: string;
	    params: string;
	    quant: string;
	    loaded: boolean;
	    vram: number;
	
	    static createFrom(source: any = {}) {
	        return new Model(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.modified = source["modified"];
	        this.family = source["family"];
	        this.params = source["params"];
	        this.quant = source["quant"];
	        this.loaded = source["loaded"];
	        this.vram = source["vram"];
	    }
	}
	export class PullProgress {
	    key: string;
	    serverID: string;
	    host: string;
	    port: number;
	    model: string;
	    status: string;
	    completed: number;
	    total: number;
	    done: boolean;
	    canceled?: boolean;
	    error?: apperr.Error;
	
	    static createFrom(source: any = {}) {
	        return new PullProgress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.serverID = source["serverID"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.model = source["model"];
	        this.status = source["status"];
	        this.completed = source["completed"];
	        this.total = source["total"];
	        this.done = source["done"];
	        this.canceled = source["canceled"];
	        this.error = this.convertValues(source["error"], apperr.Error);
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

export namespace packages {
	
	export class App {
	    id: string;
	    label: string;
	    kind: string;
	    version: string;
	    path: string;
	    configs: string[];
	    units: string[];
	    versions: string[];
	
	    static createFrom(source: any = {}) {
	        return new App(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.kind = source["kind"];
	        this.version = source["version"];
	        this.path = source["path"];
	        this.configs = source["configs"];
	        this.units = source["units"];
	        this.versions = source["versions"];
	    }
	}
	export class Update {
	    name: string;
	    current: string;
	    available: string;
	    security: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Update(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.current = source["current"];
	        this.available = source["available"];
	        this.security = source["security"];
	    }
	}
	export class Package {
	    name: string;
	    version: string;
	    summary: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Package(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.summary = source["summary"];
	        this.size = source["size"];
	    }
	}
	export class Inventory {
	    manager: string;
	    installed: Package[];
	    updates: Update[];
	    listsAge: number;
	
	    static createFrom(source: any = {}) {
	        return new Inventory(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.manager = source["manager"];
	        this.installed = this.convertValues(source["installed"], Package);
	        this.updates = this.convertValues(source["updates"], Update);
	        this.listsAge = source["listsAge"];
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
	export class NpmGlobal {
	    name: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new NpmGlobal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	    }
	}
	
	export class Setup {
	    tool: string;
	    manager: string;
	    command: string;
	    relogin: boolean;
	    canInstall: boolean;
	    installed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Setup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tool = source["tool"];
	        this.manager = source["manager"];
	        this.command = source["command"];
	        this.relogin = source["relogin"];
	        this.canInstall = source["canInstall"];
	        this.installed = source["installed"];
	    }
	}
	export class Preview {
	    command: string;
	    packages: string[];
	    failed: boolean;
	    why: string;
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.packages = source["packages"];
	        this.failed = source["failed"];
	        this.why = source["why"];
	    }
	}

	export class Outcome {
	    command: string;
	    stdout: string;
	    stderr: string;
	    notice: string;
	    exit: number;
	    stopped?: Stop;
	    ms: number;
	
	    static createFrom(source: any = {}) {
	        return new Outcome(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.stdout = source["stdout"];
	        this.stderr = source["stderr"];
	        this.notice = source["notice"];
	        this.exit = source["exit"];
	        this.stopped = this.convertValues(source["stopped"], Stop);
	        this.ms = source["ms"];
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

	export class Stop {
	    killed: boolean;
	    waited: number;
	    checked: boolean;
	    left: string[];
	
	    static createFrom(source: any = {}) {
	        return new Stop(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.killed = source["killed"];
	        this.waited = source["waited"];
	        this.checked = source["checked"];
	        this.left = source["left"];
	    }
	}

}

export namespace portable {
	
	export class Item {
	    id: string;
	    name: string;
	    host: string;
	    reason?: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.reason = source["reason"];
	    }
	}
	export class Plan {
	    mode: string;
	    add: Item[];
	    update: Item[];
	    remove: Item[];
	    same: Item[];
	    keep: Item[];
	    skip: Item[];
	    notes: Item[];
	    settings: string[];
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.add = this.convertValues(source["add"], Item);
	        this.update = this.convertValues(source["update"], Item);
	        this.remove = this.convertValues(source["remove"], Item);
	        this.same = this.convertValues(source["same"], Item);
	        this.keep = this.convertValues(source["keep"], Item);
	        this.skip = this.convertValues(source["skip"], Item);
	        this.notes = this.convertValues(source["notes"], Item);
	        this.settings = source["settings"];
	        this.fingerprint = source["fingerprint"];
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

export namespace ports {
	
	export class Firewall {
	    state: string;
	    defaultAllow: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Firewall(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.defaultAllow = source["defaultAllow"];
	    }
	}
	export class Port {
	    addr: string;
	    port: number;
	    process?: string;
	    pid?: number;
	    container?: string;
	    loopback: boolean;
	    exposed: string;
	
	    static createFrom(source: any = {}) {
	        return new Port(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.addr = source["addr"];
	        this.port = source["port"];
	        this.process = source["process"];
	        this.pid = source["pid"];
	        this.container = source["container"];
	        this.loopback = source["loopback"];
	        this.exposed = source["exposed"];
	    }
	}
	export class List {
	    ports: Port[];
	    root: boolean;
	    firewall: Firewall;
	    needsRoot?: boolean;
	    canSudo?: boolean;
	    sudoRead?: string;
	
	    static createFrom(source: any = {}) {
	        return new List(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ports = this.convertValues(source["ports"], Port);
	        this.root = source["root"];
	        this.firewall = this.convertValues(source["firewall"], Firewall);
	        this.needsRoot = source["needsRoot"];
	        this.canSudo = source["canSudo"];
	        this.sudoRead = source["sudoRead"];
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
	
	export class Site {
	    serverID: string;
	    remotePort: number;
	    localPort: number;
	    host: string;
	    token: string;
	    external: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Site(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.serverID = source["serverID"];
	        this.remotePort = source["remotePort"];
	        this.localPort = source["localPort"];
	        this.host = source["host"];
	        this.token = source["token"];
	        this.external = source["external"];
	    }
	}
	export class Tunnel {
	    id: string;
	    serverID: string;
	    remoteHost: string;
	    remotePort: number;
	    localPort: number;
	    moved: boolean;
	    hostHeader?: string;
	    conns: number;
	
	    static createFrom(source: any = {}) {
	        return new Tunnel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.serverID = source["serverID"];
	        this.remoteHost = source["remoteHost"];
	        this.remotePort = source["remotePort"];
	        this.localPort = source["localPort"];
	        this.moved = source["moved"];
	        this.hostHeader = source["hostHeader"];
	        this.conns = source["conns"];
	    }
	}

}

export namespace puttyimport {
	
	export class Candidate {
	    name: string;
	    address: string;
	    user: string;
	    port: number;
	    keyFile?: string;
	    notes?: string[];
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.address = source["address"];
	        this.user = source["user"];
	        this.port = source["port"];
	        this.keyFile = source["keyFile"];
	        this.notes = source["notes"];
	        this.exists = source["exists"];
	    }
	}
	export class Skipped {
	    name: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new Skipped(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.reason = source["reason"];
	    }
	}
	export class Listing {
	    sessions: Candidate[];
	    skipped: Skipped[];
	
	    static createFrom(source: any = {}) {
	        return new Listing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessions = this.convertValues(source["sessions"], Candidate);
	        this.skipped = this.convertValues(source["skipped"], Skipped);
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

export namespace security {
	
	export class Attempts {
	    ip: string;
	    count: number;
	    users: string[];
	    last: string;
	
	    static createFrom(source: any = {}) {
	        return new Attempts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.count = source["count"];
	        this.users = source["users"];
	        this.last = source["last"];
	    }
	}
	export class EnableCheck {
	    sshAllowed: boolean;
	    sshPort: number;
	    defaultIncoming: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new EnableCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sshAllowed = source["sshAllowed"];
	        this.sshPort = source["sshPort"];
	        this.defaultIncoming = source["defaultIncoming"];
	        this.command = source["command"];
	    }
	}
	export class Jail {
	    name: string;
	    banned: string[];
	    failedNow?: number;
	    failedTotal?: number;
	    bannedTotal?: number;
	
	    static createFrom(source: any = {}) {
	        return new Jail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.banned = source["banned"];
	        this.failedNow = source["failedNow"];
	        this.failedTotal = source["failedTotal"];
	        this.bannedTotal = source["bannedTotal"];
	    }
	}
	export class Firewall {
	    installed: boolean;
	    needsRoot: boolean;
	    active: boolean;
	    lines: string[];
	    added?: string[];
	    banned?: string[];
	    bantime?: number;
	    jails?: Jail[];
	
	    static createFrom(source: any = {}) {
	        return new Firewall(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.needsRoot = source["needsRoot"];
	        this.active = source["active"];
	        this.lines = source["lines"];
	        this.added = source["added"];
	        this.banned = source["banned"];
	        this.bantime = source["bantime"];
	        this.jails = this.convertValues(source["jails"], Jail);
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
	export class HourCount {
	    hour: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new HourCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hour = source["hour"];
	        this.count = source["count"];
	    }
	}
	
	export class Login {
	    time: string;
	    user: string;
	    ip: string;
	    method: string;
	
	    static createFrom(source: any = {}) {
	        return new Login(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = source["time"];
	        this.user = source["user"];
	        this.ip = source["ip"];
	        this.method = source["method"];
	    }
	}
	export class Plan {
	    command: string;
	    terminal: string;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.terminal = source["terminal"];
	    }
	}
	export class PasswordPlan {
	    status: Plan;
	    disable: Plan;
	    enable: Plan;
	
	    static createFrom(source: any = {}) {
	        return new PasswordPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = this.convertValues(source["status"], Plan);
	        this.disable = this.convertValues(source["disable"], Plan);
	        this.enable = this.convertValues(source["enable"], Plan);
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
	export class PasswordStatus {
	    password: string;
	    kbdInteractive: string;
	    ours: boolean;
	    blocked: string[];
	
	    static createFrom(source: any = {}) {
	        return new PasswordStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.password = source["password"];
	        this.kbdInteractive = source["kbdInteractive"];
	        this.ours = source["ours"];
	        this.blocked = source["blocked"];
	    }
	}
	
	export class Session {
	    user: string;
	    tty: string;
	    since: string;
	    from: string;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.user = source["user"];
	        this.tty = source["tty"];
	        this.since = source["since"];
	        this.from = source["from"];
	    }
	}
	export class UserCount {
	    user: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new UserCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.user = source["user"];
	        this.count = source["count"];
	    }
	}
	export class Report {
	    root: boolean;
	    sudo: boolean;
	    canSudo: boolean;
	    asRoot: boolean;
	    askSudo: boolean;
	    sudoRead?: string;
	    source: string;
	    accepted: Login[];
	    failed: Attempts[];
	    failedTotal: number;
	    invalidTotal: number;
	    failedIPs: number;
	    acceptedTotal: number;
	    targets: UserCount[];
	    hourly: HourCount[];
	    sessions: Session[];
	    last: string[];
	    lastb: string[];
	    lastbDenied: boolean;
	    ufw: Firewall;
	    fail2ban: Firewall;
	    passwordAuth: string;
	    passwordOurs: boolean;
	    disablePassword: string;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.root = source["root"];
	        this.sudo = source["sudo"];
	        this.canSudo = source["canSudo"];
	        this.asRoot = source["asRoot"];
	        this.askSudo = source["askSudo"];
	        this.sudoRead = source["sudoRead"];
	        this.source = source["source"];
	        this.accepted = this.convertValues(source["accepted"], Login);
	        this.failed = this.convertValues(source["failed"], Attempts);
	        this.failedTotal = source["failedTotal"];
	        this.invalidTotal = source["invalidTotal"];
	        this.failedIPs = source["failedIPs"];
	        this.acceptedTotal = source["acceptedTotal"];
	        this.targets = this.convertValues(source["targets"], UserCount);
	        this.hourly = this.convertValues(source["hourly"], HourCount);
	        this.sessions = this.convertValues(source["sessions"], Session);
	        this.last = source["last"];
	        this.lastb = source["lastb"];
	        this.lastbDenied = source["lastbDenied"];
	        this.ufw = this.convertValues(source["ufw"], Firewall);
	        this.fail2ban = this.convertValues(source["fail2ban"], Firewall);
	        this.passwordAuth = source["passwordAuth"];
	        this.passwordOurs = source["passwordOurs"];
	        this.disablePassword = source["disablePassword"];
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
	export class RuleSpec {
	    action: string;
	    port: string;
	    proto: string;
	    from: string;
	
	    static createFrom(source: any = {}) {
	        return new RuleSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.port = source["port"];
	        this.proto = source["proto"];
	        this.from = source["from"];
	    }
	}
	

}

export namespace shortcut {
	
	export class Run {
	    line: string;
	    nonce: string;
	
	    static createFrom(source: any = {}) {
	        return new Run(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.nonce = source["nonce"];
	    }
	}
	export class Target {
	    name: string;
	    kind: string;
	    hash: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new Target(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.hash = source["hash"];
	        this.command = source["command"];
	    }
	}

}

export namespace sshconfig {
	
	export class Candidate {
	    alias: string;
	    hostName: string;
	    user: string;
	    port: number;
	    identityFile?: string;
	    proxyJump?: string;
	    proxyCommand?: string;
	    gitOnly?: boolean;
	    knownHosts?: boolean;
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.hostName = source["hostName"];
	        this.user = source["user"];
	        this.port = source["port"];
	        this.identityFile = source["identityFile"];
	        this.proxyJump = source["proxyJump"];
	        this.proxyCommand = source["proxyCommand"];
	        this.gitOnly = source["gitOnly"];
	        this.knownHosts = source["knownHosts"];
	        this.exists = source["exists"];
	    }
	}

}

export namespace sshkeys {
	
	export class AuthorizedKey {
	    type: string;
	    fingerprint: string;
	    comment: string;
	    options: string[];
	    login: boolean;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthorizedKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.fingerprint = source["fingerprint"];
	        this.comment = source["comment"];
	        this.options = source["options"];
	        this.login = source["login"];
	        this.text = source["text"];
	    }
	}
	export class Authorized {
	    path: string;
	    keys: AuthorizedKey[];
	
	    static createFrom(source: any = {}) {
	        return new Authorized(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.keys = this.convertValues(source["keys"], AuthorizedKey);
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
	
	export class CreatePlan {
	    name: string;
	    path: string;
	    comment: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new CreatePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.comment = source["comment"];
	        this.command = source["command"];
	    }
	}
	export class GitTestPlan {
	    host: string;
	    key: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new GitTestPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.key = source["key"];
	        this.command = source["command"];
	    }
	}
	export class GitTestResult {
	    outcome: string;
	    account?: string;
	    output: string;
	
	    static createFrom(source: any = {}) {
	        return new GitTestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outcome = source["outcome"];
	        this.account = source["account"];
	        this.output = source["output"];
	    }
	}
	export class KeyPlan {
	    fingerprint: string;
	    comment: string;
	    login: boolean;
	    backup?: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new KeyPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fingerprint = source["fingerprint"];
	        this.comment = source["comment"];
	        this.login = source["login"];
	        this.backup = source["backup"];
	        this.command = source["command"];
	    }
	}
	export class LocalKey {
	    name: string;
	    path: string;
	    type: string;
	    fingerprint: string;
	    comment: string;
	    public: string;
	    encrypted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LocalKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.type = source["type"];
	        this.fingerprint = source["fingerprint"];
	        this.comment = source["comment"];
	        this.public = source["public"];
	        this.encrypted = source["encrypted"];
	    }
	}
	export class ServerKey {
	    name: string;
	    path: string;
	    type: string;
	    fingerprint: string;
	    comment: string;
	    public: string;
	
	    static createFrom(source: any = {}) {
	        return new ServerKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.type = source["type"];
	        this.fingerprint = source["fingerprint"];
	        this.comment = source["comment"];
	        this.public = source["public"];
	    }
	}

}

export namespace store {
	
	export class Credential {
	    id: string;
	    name: string;
	    user: string;
	    auth: string;
	    keyPath?: string;
	    updatedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new Credential(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.user = source["user"];
	        this.auth = source["auth"];
	        this.keyPath = source["keyPath"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class Location {
	    dir: string;
	    portable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Location(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.portable = source["portable"];
	    }
	}
	export class Server {
	    id: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    auth: string;
	    keyPath?: string;
	    color?: string;
	    tag?: string;
	    group?: string;
	    notes?: string;
	    jumpID?: string;
	    proxyCommand?: string;
	    proxyTrust?: string;
	    controlPath?: string;
	    distro?: string;
	    mac?: string;
	    updatedAt?: string;
	    version?: number;
	    protocol?: string;
	    domain?: string;
	    kind?: string;
	    wslDistro?: string;
	
	    static createFrom(source: any = {}) {
	        return new Server(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.auth = source["auth"];
	        this.keyPath = source["keyPath"];
	        this.color = source["color"];
	        this.tag = source["tag"];
	        this.group = source["group"];
	        this.notes = source["notes"];
	        this.jumpID = source["jumpID"];
	        this.proxyCommand = source["proxyCommand"];
	        this.proxyTrust = source["proxyTrust"];
	        this.controlPath = source["controlPath"];
	        this.distro = source["distro"];
	        this.mac = source["mac"];
	        this.updatedAt = source["updatedAt"];
	        this.version = source["version"];
	        this.protocol = source["protocol"];
	        this.domain = source["domain"];
	        this.kind = source["kind"];
	        this.wslDistro = source["wslDistro"];
	    }
	}

}

export namespace svc {
	
	export class Journal {
	    lines: string[];
	    restricted: boolean;
	    sudo: string;
	    askSudo: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Journal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lines = source["lines"];
	        this.restricted = source["restricted"];
	        this.sudo = source["sudo"];
	        this.askSudo = source["askSudo"];
	    }
	}
	export class Plan {
	    unit: string;
	    action: string;
	    command: string;
	    confirm: boolean;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.unit = source["unit"];
	        this.action = source["action"];
	        this.command = source["command"];
	        this.confirm = source["confirm"];
	        this.sudo = source["sudo"];
	    }
	}
	export class RemovePlan {
	    unit: string;
	    mode: string;
	    file?: string;
	    triggers: string[];
	    command: string;
	    sudo: string;
	
	    static createFrom(source: any = {}) {
	        return new RemovePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.unit = source["unit"];
	        this.mode = source["mode"];
	        this.file = source["file"];
	        this.triggers = source["triggers"];
	        this.command = source["command"];
	        this.sudo = source["sudo"];
	    }
	}
	export class Status {
	    unit: string;
	    description: string;
	    load: string;
	    active: string;
	    sub: string;
	    enabled: string;
	    activeFor: number;
	    mainPID: number;
	    memory: number;
	    restarts: number;
	    result: string;
	    file: string;
	    triggeredBy: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.unit = source["unit"];
	        this.description = source["description"];
	        this.load = source["load"];
	        this.active = source["active"];
	        this.sub = source["sub"];
	        this.enabled = source["enabled"];
	        this.activeFor = source["activeFor"];
	        this.mainPID = source["mainPID"];
	        this.memory = source["memory"];
	        this.restarts = source["restarts"];
	        this.result = source["result"];
	        this.file = source["file"];
	        this.triggeredBy = source["triggeredBy"];
	    }
	}
	export class Unit {
	    name: string;
	    load: string;
	    active: string;
	    sub: string;
	    description: string;
	
	    static createFrom(source: any = {}) {
	        return new Unit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.load = source["load"];
	        this.active = source["active"];
	        this.sub = source["sub"];
	        this.description = source["description"];
	    }
	}

}

export namespace sync {
	
	export class DeviceServer {
	    id: string;
	    name: string;
	    distro?: string;
	    at: string;
	
	    static createFrom(source: any = {}) {
	        return new DeviceServer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.distro = source["distro"];
	        this.at = source["at"];
	    }
	}
	export class Device {
	    id: string;
	    name: string;
	    os: string;
	    appVersion: string;
	    createdAt: string;
	    lastSeenAt: string;
	    revoked: boolean;
	    current: boolean;
	    servers?: DeviceServer[];
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.os = source["os"];
	        this.appVersion = source["appVersion"];
	        this.createdAt = source["createdAt"];
	        this.lastSeenAt = source["lastSeenAt"];
	        this.revoked = source["revoked"];
	        this.current = source["current"];
	        this.servers = this.convertValues(source["servers"], DeviceServer);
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
	
	export class EmergencyKit {
	    secretKey: string;
	    recoveryKey: string;
	
	    static createFrom(source: any = {}) {
	        return new EmergencyKit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.secretKey = source["secretKey"];
	        this.recoveryKey = source["recoveryKey"];
	    }
	}
	export class LinkState {
	    linked: boolean;
	    inProgress: boolean;
	    email?: string;
	    lastEmail?: string;
	    backups: string[];
	
	    static createFrom(source: any = {}) {
	        return new LinkState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.linked = source["linked"];
	        this.inProgress = source["inProgress"];
	        this.email = source["email"];
	        this.lastEmail = source["lastEmail"];
	        this.backups = source["backups"];
	    }
	}
	export class Status {
	    state: string;
	    userCode?: string;
	    verifyUrl?: string;
	    email?: string;
	    name?: string;
	    avatar?: string;
	    avatarUpload?: boolean;
	    devices?: number;
	    error?: string;
	    noKeychain?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.userCode = source["userCode"];
	        this.verifyUrl = source["verifyUrl"];
	        this.email = source["email"];
	        this.name = source["name"];
	        this.avatar = source["avatar"];
	        this.avatarUpload = source["avatarUpload"];
	        this.devices = source["devices"];
	        this.error = source["error"];
	        this.noKeychain = source["noKeychain"];
	    }
	}

}

export namespace sysmon {
	
	export class Part {
	    name: string;
	    size: number;
	    fstype?: string;
	    mount?: string;
	
	    static createFrom(source: any = {}) {
	        return new Part(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.fstype = source["fstype"];
	        this.mount = source["mount"];
	    }
	}
	export class Disk {
	    name: string;
	    model?: string;
	    size: number;
	    kind?: string;
	    parts?: Part[];
	
	    static createFrom(source: any = {}) {
	        return new Disk(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.model = source["model"];
	        this.size = source["size"];
	        this.kind = source["kind"];
	        this.parts = this.convertValues(source["parts"], Part);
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
	export class GPUProcess {
	    gpu: number;
	    pid: number;
	    type: string;
	    gpuUtil: number;
	    gpuMem: number;
	    gpuMemPct: number;
	    user: string;
	    name: string;
	    command: string;
	    cpu: number;
	    mem: number;
	
	    static createFrom(source: any = {}) {
	        return new GPUProcess(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gpu = source["gpu"];
	        this.pid = source["pid"];
	        this.type = source["type"];
	        this.gpuUtil = source["gpuUtil"];
	        this.gpuMem = source["gpuMem"];
	        this.gpuMemPct = source["gpuMemPct"];
	        this.user = source["user"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.cpu = source["cpu"];
	        this.mem = source["mem"];
	    }
	}
	export class GPUProcessList {
	    procs: GPUProcess[];
	
	    static createFrom(source: any = {}) {
	        return new GPUProcessList(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.procs = this.convertValues(source["procs"], GPUProcess);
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
	export class Iface {
	    name: string;
	    up: boolean;
	    mac?: string;
	    addrs?: string[];
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new Iface(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.up = source["up"];
	        this.mac = source["mac"];
	        this.addrs = source["addrs"];
	        this.kind = source["kind"];
	    }
	}
	
	export class Process {
	    pid: number;
	    ppid: number;
	    user: string;
	    name: string;
	    command: string;
	    state: string;
	    cpu: number;
	    mem: number;
	    memPct: number;
	    threads: number;
	    age: number;
	
	    static createFrom(source: any = {}) {
	        return new Process(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.ppid = source["ppid"];
	        this.user = source["user"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.state = source["state"];
	        this.cpu = source["cpu"];
	        this.mem = source["mem"];
	        this.memPct = source["memPct"];
	        this.threads = source["threads"];
	        this.age = source["age"];
	    }
	}
	export class ProcessList {
	    total: number;
	    procs: Process[];
	
	    static createFrom(source: any = {}) {
	        return new ProcessList(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.procs = this.convertValues(source["procs"], Process);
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
	export class SystemInfo {
	    hostname: string;
	    os: string;
	    kernel: string;
	    arch: string;
	    cpuModel: string;
	    virt: string;
	    threads?: number;
	    cores?: number;
	    sockets?: number;
	    memTotal?: number;
	    swapTotal?: number;
	    bootTime?: number;
	    timezone?: string;
	    users?: string[];
	    systemd?: string;
	    disks?: Disk[];
	    interfaces?: Iface[];
	    gateway?: string;
	    gatewayDev?: string;
	    dns?: string[];
	
	    static createFrom(source: any = {}) {
	        return new SystemInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostname = source["hostname"];
	        this.os = source["os"];
	        this.kernel = source["kernel"];
	        this.arch = source["arch"];
	        this.cpuModel = source["cpuModel"];
	        this.virt = source["virt"];
	        this.threads = source["threads"];
	        this.cores = source["cores"];
	        this.sockets = source["sockets"];
	        this.memTotal = source["memTotal"];
	        this.swapTotal = source["swapTotal"];
	        this.bootTime = source["bootTime"];
	        this.timezone = source["timezone"];
	        this.users = source["users"];
	        this.systemd = source["systemd"];
	        this.disks = this.convertValues(source["disks"], Disk);
	        this.interfaces = this.convertValues(source["interfaces"], Iface);
	        this.gateway = source["gateway"];
	        this.gatewayDev = source["gatewayDev"];
	        this.dns = source["dns"];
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

export namespace term {
	
	export class LocalShell {
	    id: string;
	    name: string;
	    default: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LocalShell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.default = source["default"];
	    }
	}

}

export namespace transfer {
	
	export class Job {
	    id: string;
	    kind: string;
	    serverID: string;
	    fromServerID?: string;
	    name: string;
	    src: string;
	    dst: string;
	    dir: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Job(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.serverID = source["serverID"];
	        this.fromServerID = source["fromServerID"];
	        this.name = source["name"];
	        this.src = source["src"];
	        this.dst = source["dst"];
	        this.dir = source["dir"];
	    }
	}
	export class UploadItem {
	    local: string;
	    name: string;
	    dir: boolean;
	    size: number;
	    exists: boolean;
	    existsDir: boolean;
	    replaceCommand?: string;
	
	    static createFrom(source: any = {}) {
	        return new UploadItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.local = source["local"];
	        this.name = source["name"];
	        this.dir = source["dir"];
	        this.size = source["size"];
	        this.exists = source["exists"];
	        this.existsDir = source["existsDir"];
	        this.replaceCommand = source["replaceCommand"];
	    }
	}
	export class UploadRequest {
	    local: string;
	    replace: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UploadRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.local = source["local"];
	        this.replace = source["replace"];
	    }
	}

}

export namespace update {
	
	export class Move {
	    from: string;
	    to: string;
	
	    static createFrom(source: any = {}) {
	        return new Move(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.from = source["from"];
	        this.to = source["to"];
	    }
	}
	export class Release {
	    version: string;
	    notes: string;
	    url: string;
	    signed: boolean;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new Release(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.notes = source["notes"];
	        this.url = source["url"];
	        this.signed = source["signed"];
	        this.size = source["size"];
	    }
	}
	export class Status {
	    current: string;
	    latest?: Release;
	    available: boolean;
	    move?: Move;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = this.convertValues(source["latest"], Release);
	        this.available = source["available"];
	        this.move = this.convertValues(source["move"], Move);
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

export namespace users {
	
	export class Caps {
	    root: boolean;
	    groups: string[];
	    sudo: string;
	    commands: string[];
	    podman: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Caps(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.root = source["root"];
	        this.groups = source["groups"];
	        this.sudo = source["sudo"];
	        this.commands = source["commands"];
	        this.podman = source["podman"];
	    }
	}
	export class Change {
	    add: string[];
	    remove: string[];
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.add = source["add"];
	        this.remove = source["remove"];
	    }
	}
	export class ServiceGrant {
	    unit: string;
	    actions: string[];
	
	    static createFrom(source: any = {}) {
	        return new ServiceGrant(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.unit = source["unit"];
	        this.actions = source["actions"];
	    }
	}
	export class FolderGrant {
	    path: string;
	    write: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FolderGrant(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.write = source["write"];
	    }
	}
	export class Grants {
	    folders: FolderGrant[];
	    services: ServiceGrant[];
	    nginx: boolean;
	    docker: boolean;
	    journal: boolean;
	    sudo: boolean;
	    cron: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Grants(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.folders = this.convertValues(source["folders"], FolderGrant);
	        this.services = this.convertValues(source["services"], ServiceGrant);
	        this.nginx = source["nginx"];
	        this.docker = source["docker"];
	        this.journal = source["journal"];
	        this.sudo = source["sudo"];
	        this.cron = source["cron"];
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
	export class Current {
	    grants: Grants;
	    opened: string[];
	    has: string[];
	    foreign: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Current(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.grants = this.convertValues(source["grants"], Grants);
	        this.opened = source["opened"];
	        this.has = source["has"];
	        this.foreign = source["foreign"];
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
	
	export class Plan {
	    command: string;
	    terminal: string;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.terminal = source["terminal"];
	    }
	}
	export class GrantPlan {
	    change: Change;
	    plan: Plan;
	
	    static createFrom(source: any = {}) {
	        return new GrantPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.change = this.convertValues(source["change"], Change);
	        this.plan = this.convertValues(source["plan"], Plan);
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
	
	export class User {
	    name: string;
	    uid: number;
	    home: string;
	    shell: string;
	    groups: string[];
	    keys: number;
	    locked: boolean;
	    expires: string;
	    davish: boolean;
	    login: string;
	
	    static createFrom(source: any = {}) {
	        return new User(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.uid = source["uid"];
	        this.home = source["home"];
	        this.shell = source["shell"];
	        this.groups = source["groups"];
	        this.keys = source["keys"];
	        this.locked = source["locked"];
	        this.expires = source["expires"];
	        this.davish = source["davish"];
	        this.login = source["login"];
	    }
	}
	export class Listing {
	    users: User[];
	    allowUsers: string[];
	    allowGroups: string[];
	
	    static createFrom(source: any = {}) {
	        return new Listing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.users = this.convertValues(source["users"], User);
	        this.allowUsers = source["allowUsers"];
	        this.allowGroups = source["allowGroups"];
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
	
	export class Removal {
	    name: string;
	    home: string;
	    homeFiles: number;
	    homeBytes: number;
	    processes: string[];
	    crontab: boolean;
	    grants: Grants;
	    elsewhere: string[];
	    more: boolean;
	    davish: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Removal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.home = source["home"];
	        this.homeFiles = source["homeFiles"];
	        this.homeBytes = source["homeBytes"];
	        this.processes = source["processes"];
	        this.crontab = source["crontab"];
	        this.grants = this.convertValues(source["grants"], Grants);
	        this.elsewhere = source["elsewhere"];
	        this.more = source["more"];
	        this.davish = source["davish"];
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
	
	export class Spec {
	    name: string;
	    key: string;
	    expires: string;
	
	    static createFrom(source: any = {}) {
	        return new Spec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.key = source["key"];
	        this.expires = source["expires"];
	    }
	}

}

