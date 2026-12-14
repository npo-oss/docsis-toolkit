"""Select GHCR aliases from the requested version and existing GitHub releases."""
import re
import sys


def tags(version, releases):
    if re.fullmatch(r"[a-f0-9]{8}", version):
        return ["sha-" + version, "main"]
    number = r"(?:0|[1-9][0-9]*)"
    stable = rf"v{number}\.{number}\.{number}"
    if not re.fullmatch(stable + rf"(?:-rc\.{number})?", version):
        raise SystemExit("Expected vMAJOR.MINOR.PATCH or vMAJOR.MINOR.PATCH-rc.N")
    if version in releases:
        raise SystemExit("A release or draft already exists for " + version)
    result = [version[1:]]
    if "-rc." in version:
        return result

    current = tuple(map(int, version[1:].split(".")))
    previous = [tuple(map(int, v[1:].split("."))) for v in releases if re.fullmatch(stable, v)]
    major, minor, _ = current
    for length, alias in [(2, f"{major}.{minor}"), (1, str(major)), (0, "latest")]:
        if not any(v >= current and v[:length] == current[:length] for v in previous):
            result.append(alias)
    return result


if __name__ == "__main__":
    print(*tags(sys.argv[1], sys.stdin.read().splitlines()))
