#!/usr/bin/env python3
"""校验两个项目的镜像目录结构、images.toml 与变体声明。"""
import sys
import tomllib
from pathlib import Path

REQUIRED_DIRS = ["docker/base", "docker/builder", "docker/runtime", "docker/common", "tests/images"]
REQUIRED_FILES = ["docker/images.toml"]


def load_images(project: Path):
    data = tomllib.loads((project / "docker/images.toml").read_text(encoding="utf-8"))
    if data.get("schema") != 2:
        raise SystemExit(f"{project}: unsupported images.toml schema")
    entries = data.get("image", [])
    if not isinstance(entries, list) or not entries:
        raise SystemExit(f"{project}: images.toml has no [[image]] entries")
    return entries


def check_project(project: Path):
    errors = []
    for d in REQUIRED_DIRS:
        if not (project / d).is_dir():
            errors.append(f"missing directory: {d}")
    for f in REQUIRED_FILES:
        if not (project / f).is_file():
            errors.append(f"missing file: {f}")
    entries = load_images(project)
    ids = set()
    defaults = {}
    artifacts = {}
    for e in entries:
        eid = e.get("id")
        component = e.get("component")
        variant = e.get("variant")
        mode = e.get("mode", "produce")
        if not eid or not component or not variant:
            errors.append(f"entry missing id/component/variant: {e}")
            continue
        if eid in ids:
            errors.append(f"duplicate id: {eid}")
        ids.add(eid)
        if mode not in ("produce", "consume"):
            errors.append(f"{eid}: invalid mode {mode}")
        if e.get("default"):
            defaults.setdefault(component, []).append(variant)
        if mode == "produce":
            dockerfile = e.get("dockerfile")
            if not dockerfile or not (project / dockerfile).is_file():
                errors.append(f"{eid}: missing dockerfile")
        else:
            if e.get("dockerfile"):
                errors.append(f"{eid}: consume must not set dockerfile")
            if not e.get("artifact"):
                errors.append(f"{eid}: consume requires artifact")
        artifact = e.get("artifact")
        if artifact:
            artifacts.setdefault(component, []).append(artifact)
    for comp, variants in defaults.items():
        if len(variants) != 1:
            errors.append(f"{comp}: expected exactly one default, got {variants}")
    for comp, arts in artifacts.items():
        if len(arts) != len(set(arts)):
            errors.append(f"{comp}: duplicate artifact")
    return entries, errors


def variant_map(entries):
    out = {}
    for e in entries:
        out.setdefault(e["component"], set()).add(e["variant"])
    return out


def main():
    if len(sys.argv) != 3:
        raise SystemExit("usage: check-layout.py <project-a> <project-b>")
    a, b = Path(sys.argv[1]), Path(sys.argv[2])
    ea, errs_a = check_project(a)
    eb, errs_b = check_project(b)
    errors = [f"{a.name}: {x}" for x in errs_a] + [f"{b.name}: {x}" for x in errs_b]
    ma, mb = variant_map(ea), variant_map(eb)
    for comp in sorted(set(ma) | set(mb)):
        if comp not in ma:
            errors.append(f"{b.name}: component {comp} missing in {a.name}")
        elif comp not in mb:
            errors.append(f"{a.name}: component {comp} missing in {b.name}")
        elif ma[comp] != mb[comp]:
            errors.append(f"{comp}: variants differ: {sorted(ma[comp])} vs {sorted(mb[comp])}")
    if errors:
        for e in errors:
            print("  ✗", e)
        return 1
    print(f"  ✓ layout ok: {a.name} <-> {b.name}")
    print(f"  ✓ components: {', '.join(sorted(ma))}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
