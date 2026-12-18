package docker

import "strings"

const groupAdvice = "add your user to the docker group (sudo usermod -aG docker $USER, then reconnect; members of docker are as powerful as root)"

func Explain(output string, name string) string {
	lowered := strings.ToLower(output)
	switch {
	case NotInstalled(lowered, "docker"):
		return "Docker is not installed on this machine, or not on this user's PATH."
	case CannotReachSocket(lowered):
		return "This user cannot talk to Docker. To fix it, " + groupAdvice + "."
	case strings.Contains(lowered, "cannot connect to the docker daemon"),
		strings.Contains(lowered, "is the docker daemon running"):
		return "Docker is installed but not running. Start it on the machine with: sudo systemctl start docker."
	case strings.Contains(lowered, "no such container"), strings.Contains(lowered, "no such object"):
		if name == "" {
			return "That container is no longer on this machine."
		}
		return "There is no container named " + name + " on this machine. docker ps lists the ones that are running."
	}
	return ""
}

func CannotReachSocket(lowered string) bool {
	return strings.Contains(lowered, "permission denied") && strings.Contains(lowered, "docker")
}

func NotInstalled(lowered string, program string) bool {
	return strings.Contains(lowered, program+": command not found") ||
		strings.Contains(lowered, program+": not found") ||
		strings.Contains(lowered, "exec: "+program+": not found")
}
