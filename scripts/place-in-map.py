#!/usr/bin/env python3
"""Place a new feature in an application's map, for the template and consumer tests.

    place-in-map.py <addons.go> <kind> <id> [element...]

kind is a kind `dashygotui new` takes, elements of a subpage aside, and id
the feature's Go name prefix, as `dashygotui new` writes it (storageLimit for
storage_limit). A shortcut joins Map.Shortcuts, a hook Map.Hooks; anything else
goes on a new last page, so the rows already there keep their numbers. A
subpage is placed as a window holding the elements given after its id, and a
list of steps, which is a function in a <name>_map.go, is given them as its Items.
"""
import glob
import os
import sys


def closing(src, open_at):
    """Index of the brace that closes the one at open_at."""
    depth = 0
    for i in range(open_at, len(src)):
        if src[i] == "{":
            depth += 1
        elif src[i] == "}":
            depth -= 1
            if depth == 0:
                return i
    raise SystemExit("place-in-map: unbalanced braces")


def main():
    path, kind, ident = sys.argv[1], sys.argv[2], sys.argv[3]
    src = open(path).read()
    if kind == "shortcut":
        key = "Shortcuts: []dashboard.Shortcut{"
        if key in src:
            src = src.replace(key, key + ident + "Shortcut, ", 1)
        else:
            src = src.replace("return dashboard.Map{", "return dashboard.Map{\n\t\t" + key + ident + "Shortcut},", 1)
    elif kind == "map":
        start = src.index("Pages: []dashboard.Page{") + len("Pages: []dashboard.Page")
        end = closing(src, start)
        src = src[:end] + ident + "Page(),\n" + src[end:]
    elif kind == "hook":
        key = "Hooks: []dashboard.Hook{"
        if key in src:
            src = src.replace(key, key + ident + "Hook, ", 1)
        else:
            src = src.replace("return dashboard.Map{", "return dashboard.Map{\n\t\t" + key + ident + "Hook},", 1)
    else:
        panel = {
            "widget": "{Widget: %sWidget}" % ident,
            "opt": '{Title: "New", Items: []dashboard.Addon{%sOpt}}' % ident,
            "job": '{Title: "New", Items: []dashboard.Addon{%sJob}}' % ident,
            "setting": '{Title: "New", Items: []dashboard.Addon{%sSetting}}' % ident,
            "steps": '{Title: "New", Items: []dashboard.Addon{%sSteps()}}' % ident,
            "view": '{Title: "New", Items: []dashboard.Addon{%sView}}' % ident,
            "table": '{Title: "New", Items: []dashboard.Addon{%sTable}}' % ident,
            "modal": '{Title: "New", Items: []dashboard.Addon{%sModalOpt}}' % ident,
            "page": None,
            "subpage": '{Title: "New", Items: []dashboard.Addon{dashboard.Page{Row: %sSubpage, '
                       'Panels: []dashboard.Panel{{Title: "In", Items: []dashboard.Addon{%s}}}}}}'
                       % (ident, ", ".join(sys.argv[4:])),
        }.get(kind)
        if kind == "steps":
            for name in glob.glob(os.path.join(os.path.dirname(path), "*_map.go")):
                part = open(name).read()
                if "func %sSteps()" % ident in part:
                    items = "Items: []dashboard.Addon{"
                    open(name, "w").write(part.replace(items, items + "\n" + "".join(e + ",\n" for e in sys.argv[4:]), 1))
        start = src.index("Pages: []dashboard.Page{") + len("Pages: []dashboard.Page")
        end = closing(src, start)
        if kind == "page":  # a tab's behaviour: a new tab that uses it
            page = '{Title: "New page", Badge: %sTabBadge, Session: %sTabSession},\n' % (ident, ident)
        elif panel is None:
            raise SystemExit("place-in-map: unknown kind " + kind)
        else:
            page = '{Title: "New %s", Panels: []dashboard.Panel{%s}},\n' % (kind, panel)
        src = src[:end] + page + src[end:]
    open(path, "w").write(src)


main()
