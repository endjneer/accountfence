#!/usr/bin/env python3
"""Dati di Claude Code tra utente principale e utente isolato.

  settings  scrive ~/.claude/settings.json dell'isolato: preferenze del principale + regole di deny
  migrate   sposta all'isolato cronologia, memoria, plugin e skill legati agli elementi migrati
  clean     ripulisce il principale: temporanei di Claude e tracce dell'account isolato

Gira come root da install.sh, che poi sistema la proprietà dei file.
Con --dry-run (anche come utente normale) stampa cosa farebbe senza toccare nulla.
"""
import argparse
import json
import os
import re
import shutil
import tempfile
from pathlib import Path

DRY = False


def log(msg):
    print(f"  {msg}")


def slug(path):
    # Claude Code nomina le cartelle dei progetti così: /home/a/b.c -> -home-a-b-c
    return re.sub(r"[^A-Za-z0-9]", "-", str(path))


def load_json(path, default):
    try:
        return json.loads(Path(path).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return default


def save_json(path, data):
    write_text(path, json.dumps(data, indent=2, ensure_ascii=False) + "\n")


def write_text(path, text):
    """Scrittura atomica che conserva proprietario e permessi del file esistente."""
    path = Path(path)
    if DRY:
        return
    path.parent.mkdir(parents=True, exist_ok=True)
    st = path.stat() if path.exists() else None
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.")
    with os.fdopen(fd, "w", encoding="utf-8", errors="surrogateescape") as f:
        f.write(text)
    if st:
        os.chmod(tmp, st.st_mode)
        os.chown(tmp, st.st_uid, st.st_gid)
    os.replace(tmp, path)


def move(src, dst):
    log(f"sposto {src} -> {dst}")
    if not DRY:
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.move(str(src), str(dst))


def copy(src, dst):
    log(f"copio {src} -> {dst}")
    if DRY:
        return
    dst.parent.mkdir(parents=True, exist_ok=True)
    if src.is_dir():
        shutil.copytree(src, dst, symlinks=True, dirs_exist_ok=True)
    else:
        shutil.copy2(src, dst)


def remove(path):
    log(f"elimino {path}")
    if DRY:
        return
    if path.is_dir() and not path.is_symlink():
        shutil.rmtree(path)
    else:
        path.unlink()


def rewrite_paths(path, old, new):
    """Sostituisce old con new in un file di testo, o nei file di testo di una cartella."""
    files = [path] if path.is_file() else [
        p for p in path.rglob("*")
        if p.is_file() and not p.is_symlink() and p.suffix in {".jsonl", ".json", ".md"}
    ]
    for f in files:
        text = f.read_text(encoding="utf-8", errors="surrogateescape")
        if old in text:
            write_text(f, text.replace(old, new))


class Ctx:
    def __init__(self, a):
        self.main_home = Path(a.main_home)
        self.iso_home = Path(a.iso_home)
        self.src = self.main_home / ".claude"
        self.dst = self.iso_home / ".claude"
        self.old = f"{self.main_home}/"
        self.new = f"{self.iso_home}/"
        self.items = a.items.split()
        self.moved_paths = [f"{self.main_home}/{i}" for i in self.items]
        self.prefixes = [slug(p) for p in self.moved_paths]
        self.a = a

    def is_moved_path(self, path):
        return any(path == p or path.startswith(p + "/") for p in self.moved_paths)

    def is_moved_slug(self, name):
        return any(name == p or name.startswith(p + "-") for p in self.prefixes)


def cmd_settings(c):
    """Preferenze del principale (senza le chiavi da spostare) + regole di deny per l'isolato."""
    target = c.dst / "settings.json"
    data = load_json(target, None)
    if data is None:
        data = load_json(c.src / "settings.json", {})
        for key in c.a.move_keys.split() + ["permissions", "hooks", "statusLine"]:
            data.pop(key, None)
    deny = data.setdefault("permissions", {}).setdefault("deny", [])
    rules = [f"Bash(*{org}*)" for org in c.a.deny_orgs.split()]
    rules += [f"Read(/{c.main_home}/**)", "Read(//mnt/c/**)"]
    for rule in rules:
        if rule not in deny:
            deny.append(rule)
    log(f"{target}: deny = {deny}")
    save_json(target, data)

    # Il Claude del principale legge la home dell'isolato ma non ci scrive. Il verso opposto
    # resta chiuso (home del principale 750 + regola Read sopra). Via le regole vecchie che
    # gli vietavano anche letture e comandi lì.
    main_target = c.src / "settings.json"
    main = load_json(main_target, {})
    main_deny = main.setdefault("permissions", {}).setdefault("deny", [])
    for rule in (f"Read(/{c.iso_home}/**)", f"Bash(*{c.iso_home}*)"):
        if rule in main_deny:
            main_deny.remove(rule)
    rule = f"Edit(/{c.iso_home}/**)"
    if rule not in main_deny:
        main_deny.append(rule)
    log(f"{main_target}: deny = {main_deny}")
    save_json(main_target, main)


def cmd_migrate(c):
    # Cartelle dei progetti (conversazioni, memoria di progetto, subagent).
    sessions = set()
    projects = c.src / "projects"
    for d in sorted(projects.iterdir()) if projects.is_dir() else []:
        if not (d.is_dir() and c.is_moved_slug(d.name)):
            continue
        sessions |= {p.stem for p in d.glob("*.jsonl")}
        sessions |= {p.name for p in d.iterdir() if p.is_dir() and p.name != "memory"}
        target = c.dst / "projects" / (slug(c.iso_home) + d.name[len(slug(c.main_home)):])
        move(d, target)
        if not DRY:
            rewrite_paths(target, c.old, c.new)

    # Dati per sessione.
    for sub in ("file-history", "session-env", "todos"):
        for sid in sorted(sessions):
            if (c.src / sub / sid).exists():
                move(c.src / sub / sid, c.dst / sub / sid)

    # Cronologia dei prompt.
    hist = c.src / "history.jsonl"
    if hist.exists():
        keep, moved = [], []
        for line in hist.read_text(encoding="utf-8", errors="surrogateescape").splitlines(keepends=True):
            try:
                project = json.loads(line).get("project") or ""
            except ValueError:
                project = ""
            (moved if c.is_moved_path(project) else keep).append(line)
        log(f"history.jsonl: {len(moved)} righe all'isolato, {len(keep)} restano")
        if moved and not DRY:
            dst_hist = c.dst / "history.jsonl"
            existing = dst_hist.read_text(encoding="utf-8", errors="surrogateescape") if dst_hist.exists() else ""
            write_text(dst_hist, existing + "".join(l.replace(c.old, c.new) for l in moved))
            write_text(hist, "".join(keep))

    # Memoria della home: si spostano le note che nominano un elemento migrato,
    # si copiano quelle elencate in COPY_HOME_MEMORIES, le altre restano al principale.
    mem_src = c.src / "projects" / slug(c.main_home) / "memory"
    mem_dst = c.dst / "projects" / slug(c.iso_home) / "memory"
    index = mem_src / "MEMORY.md"
    if index.exists():
        to_copy = set(c.a.copy_memories.split())
        keep_lines, dst_lines = [], []
        for line in index.read_text(encoding="utf-8").splitlines(keepends=True):
            m = re.search(r"\]\(([^)]+)\)", line)
            name = m.group(1) if m else None
            if name in to_copy and (mem_src / name).exists():
                if not (mem_dst / name).exists():
                    copy(mem_src / name, mem_dst / name)
                keep_lines.append(line)
                dst_lines.append(line)
            elif name and (mem_src / name).exists() and any(i.lower() in line.lower() for i in c.items):
                move(mem_src / name, mem_dst / name)
                dst_lines.append(line)
            else:
                keep_lines.append(line)
        if dst_lines:
            dst_index = mem_dst / "MEMORY.md"
            existing = dst_index.read_text(encoding="utf-8") if dst_index.exists() else ""
            write_text(dst_index, existing + "".join(l for l in dst_lines if l not in existing))
            write_text(index, "".join(keep_lines))

    # Plugin: stessa dotazione, percorsi aggiornati.
    if (c.src / "plugins").is_dir() and not (c.dst / "plugins").exists():
        copy(c.src / "plugins", c.dst / "plugins")
        for f in (c.dst / "plugins").glob("*.json") if not DRY else []:
            rewrite_paths(f, c.old, c.new)

    # Skill utente da copiare e skill sincronizzate dall'account isolato.
    for name in c.a.copy_skills.split():
        if (c.src / "skills" / name).is_dir() and not (c.dst / "skills" / name).exists():
            copy(c.src / "skills" / name, c.dst / "skills" / name)
    account = load_json(c.main_home / ".claude.json", {}).get("oauthAccount") or {}
    if account.get("emailAddress") == c.a.iso_email:
        bucket = f"{account.get('organizationUuid')}_{account.get('accountUuid')}"
        for name in (bucket, f".bucket-{bucket}"):
            if (c.src / "skills" / "synced" / name).exists():
                move(c.src / "skills" / "synced" / name, c.dst / "skills" / "synced" / name)

    # Chiavi di settings.json che appartengono all'isolato.
    main_settings = load_json(c.src / "settings.json", {})
    moved_keys = [k for k in c.a.move_keys.split() if k in main_settings]
    if moved_keys:
        iso_settings = load_json(c.dst / "settings.json", {})
        for k in moved_keys:
            iso_settings[k] = main_settings.pop(k)
        log(f"settings.json: sposto {moved_keys}")
        save_json(c.dst / "settings.json", iso_settings)
        save_json(c.src / "settings.json", main_settings)


def cmd_clean(c):
    # Temporanei di Claude: si rigenerano da soli.
    for sub in ("paste-cache", "shell-snapshots", "session-env", "cache", "backups"):
        d = c.src / sub
        for p in sorted(d.iterdir()) if d.is_dir() else []:
            remove(p)
    if (c.src / "mcp-needs-auth-cache.json").exists():
        remove(c.src / "mcp-needs-auth-cache.json")

    # Tracce dell'account isolato e dei progetti spostati in ~/.claude.json del principale.
    cfg_path = c.main_home / ".claude.json"
    cfg = load_json(cfg_path, None)
    if cfg is not None:
        gone = [p for p in cfg.get("projects", {}) if c.is_moved_path(p)]
        for p in gone:
            del cfg["projects"][p]
        repos = cfg.get("githubRepoPaths", {})
        for repo in list(repos):
            repos[repo] = [p for p in repos[repo] if not c.is_moved_path(p)]
            if not repos[repo]:
                del repos[repo]
        cfg.pop("githubWebConnectionStatusCache", None)
        log(f"{cfg_path}: tolti {len(gone)} progetti spostati e i riferimenti GitHub relativi")
        # Il principale collegato all'account dell'isolato: lo scollego (poi si rifà il login giusto).
        if (cfg.get("oauthAccount") or {}).get("emailAddress") == c.a.iso_email:
            log(f"il principale era collegato a {c.a.iso_email}: lo scollego")
            cfg.pop("oauthAccount")
            if (c.src / ".credentials.json").exists():
                remove(c.src / ".credentials.json")
        save_json(cfg_path, cfg)

    # Versioni vecchie di Claude Code (resta quella in uso).
    versions = c.main_home / ".local/share/claude/versions"
    current = (c.main_home / ".local/bin/claude").resolve()
    for v in sorted(versions.iterdir()) if versions.is_dir() else []:
        if v.resolve() != current:
            remove(v)

    # Residui: vecchia installazione npm di Claude, cache npm e pip.
    for rel in (".cache/claude-cli-nodejs", ".npm", ".cache/pip"):
        if (c.main_home / rel).exists():
            remove(c.main_home / rel)


def main():
    global DRY
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("command", choices=["settings", "migrate", "clean"])
    p.add_argument("--main-home", required=True)
    p.add_argument("--iso-home", required=True)
    p.add_argument("--iso-email", default="")
    p.add_argument("--items", default="")
    p.add_argument("--deny-orgs", default="")
    p.add_argument("--copy-skills", default="")
    p.add_argument("--move-keys", default="")
    p.add_argument("--copy-memories", default="")
    p.add_argument("--dry-run", action="store_true")
    a = p.parse_args()
    DRY = a.dry_run
    {"settings": cmd_settings, "migrate": cmd_migrate, "clean": cmd_clean}[a.command](Ctx(a))


if __name__ == "__main__":
    main()
