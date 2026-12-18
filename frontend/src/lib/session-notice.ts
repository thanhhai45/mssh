const NOTICES: ReadonlyArray<readonly [RegExp, string]> = [
    [/maxstartups/, 'Server busy, try again'],
    [/expiredtoken|token has expired|has expired|have expired|is expired/, 'Session expired'],
    [/ended the session with|not in a valid state/, 'Disconnected by timeout'],
    [/i\/o timeout|deadline exceeded|timed out|did not answer within/, 'Connection timed out'],
    [/key mismatch|host key .* has changed/, 'Host key changed'],
    [/unable to authenticate|refused the credentials|permission denied/, 'Authentication failed'],
    [/connection refused/, 'Connection refused'],
    [/no route to host|network is unreachable|no such host|targetnotconnected|not reachable/, 'Host unreachable'],
    [/closed the connection|connection reset|broken pipe|\beof\b/, 'Connection lost'],
    [/no aws credentials|unable to locate credentials|did not accept the keys/, 'AWS credentials invalid'],
    [/has no region|specify a region/, 'AWS region missing'],
    [/profile .* is not configured/, 'AWS profile not found'],
    [/accessdenied|not allowed to run/, 'Access denied'],
    [/aws cli is not installed/, 'AWS CLI not installed'],
    [/session manager plugin is not installed/, 'Session Manager plugin not installed'],
    [/ssh command is not installed/, 'ssh not installed'],
    [/ssh-agent/, 'ssh-agent not running'],
    [/encryption algorithm|no common algo/, 'Unsupported server encryption'],
    [/no username/, 'Username missing'],
    [/key file .* not readable|read key|parse key/, 'SSH key unreadable'],
    [/no instance id|not an instance/, 'Instance not found'],
    [/no ssh host alias/, 'SSH host alias missing'],
]

export function sessionNotice(raw: string): string {
    const lowered = raw.toLowerCase()
    for (const [pattern, notice] of NOTICES) {
        if (pattern.test(lowered)) return notice
    }
    return 'Connection failed'
}
