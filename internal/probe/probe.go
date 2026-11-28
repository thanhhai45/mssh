package probe

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"mssh/internal/remote"
)

const script = `exec 2>/dev/null
uname -s
echo @@os
cat /etc/os-release
echo @@kernel
uname -r
echo @@architecture
uname -m
echo @@hostname
uname -n
echo @@cores
nproc
echo @@cpu
grep -m1 -i 'model name' /proc/cpuinfo || lscpu | grep -m1 -i 'model name'
echo @@reboot
test -f /var/run/reboot-required && echo yes
echo @@instance
case "$(cat /sys/class/dmi/id/sys_vendor /sys/hypervisor/uuid)" in
*Amazon*|ec2*)
	token=$(curl -s -m 1 -X PUT -H 'X-aws-ec2-metadata-token-ttl-seconds: 60' http://169.254.169.254/latest/api/token)
	curl -s -m 1 -H "X-aws-ec2-metadata-token: $token" http://169.254.169.254/latest/meta-data/instance-type
	echo
	;;
esac
PATH="$HOME/.rbenv/shims:$HOME/.pyenv/shims:$HOME/.asdf/shims:$HOME/.local/share/mise/shims:$HOME/.volta/bin:$HOME/.rvm/bin:/usr/local/go/bin:$PATH"
for directory in "$HOME"/.nvm/versions/node/*/bin; do
	test -d "$directory" && PATH="$directory:$PATH"
done
version() {
	echo "@@runtime $1"
	command -v "$2" && "$2" $3 2>&1 | head -n 1
}
version ruby ruby -v
version node node -v
version python python3 -V
version php php -v
version go go version
version java java -version
version nginx nginx -v
version docker docker --version
version postgres psql --version
version mysql mysql --version
version redis redis-server --version
exit 0`

var Command = "sh -c " + remote.Quote(script)

var ErrNotLinux = errors.New("the probe only describes Linux machines")

var runtimeNames = []string{"ruby", "node", "python", "php", "go", "java", "nginx", "docker", "postgres", "mysql", "redis"}

type Runtime struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Path    string `json:"path"`
	Manager string `json:"manager"`
}

type Machine struct {
	OS             string    `json:"os"`
	OSID           string    `json:"osId"`
	OSVersion      string    `json:"osVersion"`
	Kernel         string    `json:"kernel"`
	Architecture   string    `json:"architecture"`
	Hostname       string    `json:"hostname"`
	Cores          int       `json:"cores"`
	CPUModel       string    `json:"cpuModel"`
	RebootRequired bool      `json:"rebootRequired"`
	InstanceType   string    `json:"instanceType"`
	Runtimes       []Runtime `json:"runtimes"`
}

func Parse(output []byte) (Machine, error) {
	system, sections := remote.Sections(output)
	if system != "Linux" {
		return Machine{}, ErrNotLinux
	}

	release := parseOSRelease(sections["os"])
	machine := Machine{
		OS:             release["PRETTY_NAME"],
		OSID:           release["ID"],
		OSVersion:      release["VERSION_ID"],
		Kernel:         firstLine(sections["kernel"]),
		Architecture:   firstLine(sections["architecture"]),
		Hostname:       firstLine(sections["hostname"]),
		CPUModel:       afterColon(firstLine(sections["cpu"])),
		RebootRequired: firstLine(sections["reboot"]) == "yes",
		InstanceType:   instanceType(firstLine(sections["instance"])),
		Runtimes:       []Runtime{},
	}
	if machine.OS == "" {
		machine.OS = strings.TrimSpace(release["NAME"] + " " + release["VERSION_ID"])
	}
	machine.Cores, _ = strconv.Atoi(firstLine(sections["cores"]))

	for _, name := range runtimeNames {
		if found, valid := parseRuntime(name, sections["runtime "+name]); valid {
			machine.Runtimes = append(machine.Runtimes, found)
		}
	}
	return machine, nil
}

func firstLine(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[0])
}

func afterColon(line string) string {
	_, value, found := strings.Cut(line, ":")
	if !found {
		return ""
	}
	return strings.Join(strings.Fields(value), " ")
}

func parseOSRelease(lines []string) map[string]string {
	values := make(map[string]string, len(lines))
	for _, line := range lines {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found || strings.HasPrefix(key, "#") {
			continue
		}
		values[key] = unquote(value)
	}
	return values
}

func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\$`, `$`, "\\`", "`").Replace(value)
}

var instanceTypePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*\.[a-z0-9]+$`)

func instanceType(line string) string {
	if instanceTypePattern.MatchString(line) {
		return line
	}
	return ""
}

var versionPattern = regexp.MustCompile(`\d+(?:\.\d+)+`)

func parseRuntime(name string, lines []string) (Runtime, bool) {
	if len(lines) < 2 {
		return Runtime{}, false
	}
	path := strings.TrimSpace(lines[0])
	if !strings.HasPrefix(path, "/") {
		return Runtime{}, false
	}
	line := lines[1]
	if _, distribution, found := strings.Cut(line, "Distrib "); found {
		line = distribution
	}
	version := versionPattern.FindString(line)
	if version == "" {
		return Runtime{}, false
	}
	return Runtime{Name: name, Version: version, Path: path, Manager: managerOf(path)}, true
}

var managers = []struct {
	fragment string
	name     string
}{
	{"/.rbenv/", "rbenv"},
	{"/.rvm/", "rvm"},
	{"/.nvm/", "nvm"},
	{"/.pyenv/", "pyenv"},
	{"/.asdf/", "asdf"},
	{"/mise/", "mise"},
	{"/.volta/", "volta"},
	{"/snap/", "snap"},
	{"/usr/local/", "local"},
}

func managerOf(path string) string {
	for _, manager := range managers {
		if strings.Contains(path, manager.fragment) {
			return manager.name
		}
	}
	return "system"
}
