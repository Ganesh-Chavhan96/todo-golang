"""Acceptance checks for specs/004-schema. Run: python specs/004-schema/validate.py

Applies the migrations with the standard sqlite3 module (splitting on the goose
markers), then checks up/down/up, the data rules, the query plans and the
table/column parity with the DBML files.
"""

import pathlib
import re
import sqlite3
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
failures = []


def check(ok, label):
    print(("ok   " if ok else "FAIL ") + label)
    if not ok:
        failures.append(label)


def sections(service):
    ups, downs = [], []
    for path in sorted((ROOT / "internal" / service / "store" / "migrations").glob("*.sql")):
        up, down = path.read_text(encoding="utf-8").split("-- +goose Up")[1].split("-- +goose Down")
        ups.append(up)
        downs.insert(0, down)
    return ups, downs


def run(db, scripts):
    for script in scripts:
        db.executescript("BEGIN;" + script + "COMMIT;")


def objects(db):
    return db.execute("SELECT name FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'").fetchall()


def connect():
    db = sqlite3.connect(":memory:", isolation_level=None)
    db.execute("PRAGMA foreign_keys = ON")
    return db


def rejects(db, sql, label):
    try:
        db.execute(sql)
    except sqlite3.IntegrityError:
        check(True, label)
    else:
        check(False, label)


def accepts(db, sql, label):
    try:
        db.execute(sql)
    except sqlite3.Error as err:
        check(False, f"{label}: {err}")
    else:
        check(True, label)


def parity(service, db):
    text = (ROOT / "docs" / "design" / "schema" / f"{service}.dbml").read_text(encoding="utf-8")
    dbml = {}
    for table, body in re.findall(r"^Table (\w+) \{\n(.*?)^\}", text, re.M | re.S):
        columns = re.sub(r"^  (indexes|checks) \{.*?^  \}", "", body, flags=re.M | re.S)
        dbml[table] = {
            name: (kind.upper(), "not null" in settings or re.search(r"\bpk\b", settings) is not None)
            for name, kind, settings in re.findall(r"^  (\w+) (\w+)(.*)$", columns, re.M)
        }
    sql = {}
    for (table,) in db.execute("SELECT name FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'"):
        sql[table] = {
            row[1]: (row[2], bool(row[3]) or bool(row[5]))
            # table_xinfo, unlike table_info, also lists generated columns.
            for row in db.execute(f"PRAGMA table_xinfo({table})")
        }
    check(dbml == sql, f"{service}: DBML and SQL tables, columns, types and nullability match")
    dbml_indexes = set(re.findall(r"name: '((?:idx|uq)_\w+)'", text))
    sql_indexes = {r[0] for r in db.execute("SELECT name FROM sqlite_schema WHERE type='index' AND sql IS NOT NULL")}
    check(dbml_indexes == sql_indexes, f"{service}: DBML and SQL named indexes match")


def auth_rules(db):
    user = "INSERT INTO users (id,email,username,password_hash,display_name,created_at,updated_at) VALUES"
    accepts(db, f"{user} ('u1','a@x.io','Alice','h','n','t','t')", "auth: insert user")
    rejects(db, f"{user} ('u2','A@X.IO','bob','h','n','t','t')", "auth: email unique ignoring case")
    rejects(db, f"{user} ('u3','c@x.io','ALICE','h','n','t','t')", "auth: username unique ignoring case")
    rejects(db, "INSERT INTO users (id,email,username,password_hash,created_at,updated_at) "
            "VALUES ('u4','d@x.io','dan','h','t','t')", "auth: user needs a display_name")
    token = "INSERT INTO refresh_tokens (id,user_id,family_id,token_hash,expires_at,created_at) VALUES"
    accepts(db, f"{token} ('r1','u1','f','h1','t','t')", "auth: insert token")
    accepts(db, f"{token} ('r2','u1','f','h2','t','t')", "auth: insert rotated token")
    accepts(db, "UPDATE refresh_tokens SET replaced_by='r2' WHERE id='r1'", "auth: link rotation")
    rejects(db, f"{token} ('r3','u1','f','h1','t','t')", "auth: token_hash unique")
    rejects(db, f"{token} ('r4','nobody','f','h4','t','t')", "auth: token needs a user")
    accepts(db, "DELETE FROM refresh_tokens WHERE id='r2'", "auth: delete replacement token")
    check(db.execute("SELECT replaced_by FROM refresh_tokens WHERE id='r1'").fetchone() == (None,),
          "auth: replaced_by set to null")
    accepts(db, "DELETE FROM users WHERE id='u1'", "auth: delete user")
    check(db.execute("SELECT count(*) FROM refresh_tokens").fetchone() == (0,), "auth: tokens cascade")


def todo_rules(db):
    accepts(db, "INSERT INTO projects (id,owner_id,name,created_at,updated_at) VALUES ('p','u','n','t','t')",
            "todo: insert project")
    member = "INSERT INTO project_members VALUES"
    accepts(db, f"{member} ('p','u','owner','t')", "todo: insert member")
    rejects(db, f"{member} ('p','u','collaborator','t')", "todo: one membership per user")
    rejects(db, f"{member} ('p','v','admin','t')", "todo: unknown role")
    # The schema only rejects a second owner. At least one owner is the service's job:
    # it creates the project and its owner row in one transaction.
    rejects(db, f"{member} ('p','v','owner','t')", "todo: second owner rejected")
    accepts(db, f"{member} ('p','w','collaborator','t')", "todo: insert collaborator")
    rejects(db, "UPDATE project_members SET role='owner' WHERE project_id='p' AND user_id='w'",
            "todo: promotion to second owner rejected")
    invite = "INSERT INTO invitations (id,project_id,inviter_id,invitee_id,status,expires_at,created_at) VALUES"
    accepts(db, f"{invite} ('i1','p','u','v','pending','t','t')", "todo: insert invite")
    rejects(db, f"{invite} ('i2','p','u','v','pending','t','t')", "todo: second pending invite rejected")
    accepts(db, "UPDATE invitations SET status='declined' WHERE id='i1'", "todo: decline invite")
    accepts(db, f"{invite} ('i3','p','u','v','pending','t','t')", "todo: re-invite after decline")
    rejects(db, f"{invite} ('i4','p','u','w','lost','t','t')", "todo: unknown invite status")
    todo = "INSERT INTO todos (id,project_id,title,creator_id,position,created_at,updated_at{}) VALUES ('{}','{}','x','u',1024,'t','t'{})"
    accepts(db, todo.format("", "d", "p", ""), "todo: insert todo")
    rejects(db, todo.format(",status", "e1", "p", ",'blocked'"), "todo: unknown status")
    rejects(db, todo.format(",priority", "e2", "p", ",4"), "todo: unknown priority")
    rejects(db, todo.format(",trashed_with_project", "e3", "p", ",1"), "todo: trashed_with_project needs deleted_at")
    rejects(db, todo.format(",deleted_at", "e4", "p", ",'t'"), "todo: deleted_at needs deleted_by")
    rejects(db, todo.format("", "e5", "nope", ""), "todo: todo needs a project")
    accepts(db, "INSERT INTO subtasks VALUES ('s','d','x',0,1024,'t','t')", "todo: insert subtask")
    rejects(db, "INSERT INTO subtasks VALUES ('s2','d','x',2,1024,'t','t')", "todo: done is 0 or 1")
    outbox = "INSERT INTO outbox (event_id,project_id,type,payload,created_at) VALUES"
    accepts(db, f"{outbox} ('e1','p','T','{{}}','t')", "todo: insert event")
    rejects(db, f"{outbox} ('e1','p','T','{{}}','t')", "todo: event_id unique")
    rejects(db, f"{outbox} ('e2','p','T','not json','t')", "todo: payload is JSON")
    db.execute("DELETE FROM outbox")
    db.execute(f"{outbox} ('e3','p','T','{{}}','t')")
    check(db.execute("SELECT seq FROM outbox").fetchone()[0] > 1, "todo: outbox seq not reused")
    accepts(db, "DELETE FROM projects WHERE id='p'", "todo: delete project")
    for table in ("project_members", "invitations", "todos", "subtasks"):
        check(db.execute(f"SELECT count(*) FROM {table}").fetchone() == (0,), f"todo: {table} cascade")
    check(db.execute("SELECT count(*) FROM outbox").fetchone() == (1,), "todo: outbox kept")


# (label, index the plan must use, whether the index must also give the order, query)
PLANS = {
    "auth": [
        ("revoke family", "idx_refresh_tokens_family_id", False,
         "UPDATE refresh_tokens SET revoked_at='t' WHERE family_id=?"),
        ("token cleanup", "idx_refresh_tokens_expires_at", False,
         "DELETE FROM refresh_tokens WHERE expires_at<?"),
    ],
    "todo": [
        ("projects of a user", "idx_project_members_user", True,
         "SELECT p.* FROM project_members m JOIN projects p ON p.id=m.project_id "
         "WHERE m.user_id=? AND p.deleted_at IS NULL AND m.project_id>? ORDER BY m.project_id LIMIT 26"),
        ("trashed projects", "idx_projects_trash", True,
         "SELECT p.* FROM projects p WHERE p.deleted_at IS NOT NULL AND (p.deleted_at,p.id)<(?,?) "
         "AND EXISTS (SELECT 1 FROM project_members m WHERE m.project_id=p.id AND m.user_id=?) "
         "ORDER BY p.deleted_at DESC, p.id DESC LIMIT 26"),
        ("project purge", "idx_projects_trash", False,
         "SELECT id FROM projects WHERE deleted_at IS NOT NULL AND deleted_at<?"),
        ("members", "idx_project_members_list", True,
         "SELECT * FROM project_members WHERE project_id=? AND (joined_at,user_id)>(?,?) "
         "ORDER BY joined_at, user_id LIMIT 26"),
        ("project invitations", "idx_invitations_project", True,
         "SELECT * FROM invitations WHERE project_id=? AND (created_at,id)<(?,?) "
         "ORDER BY created_at DESC, id DESC LIMIT 26"),
        ("invitation inbox", "idx_invitations_invitee", True,
         "SELECT * FROM invitations WHERE invitee_id=? AND status='pending' AND (created_at,id)<(?,?) "
         "ORDER BY created_at DESC, id DESC LIMIT 26"),
        ("invitation expiry", "idx_invitations_expiry", False,
         "UPDATE invitations SET status='expired' WHERE status='pending' AND expires_at<?"),
        ("board column", "idx_todos_board", True,
         "SELECT * FROM todos WHERE project_id=? AND status=? AND deleted_at IS NULL AND (position,id)>(?,?) "
         "ORDER BY position, id LIMIT 26"),
        ("board, default sort", "idx_todos_status_position", True,
         "SELECT * FROM todos WHERE project_id=? AND deleted_at IS NULL AND (status_rank,position,id)>(?,?,?) "
         "ORDER BY status_rank, position, id LIMIT 26"),
        ("todos by creation", "idx_todos_created", True,
         "SELECT * FROM todos WHERE project_id=? AND deleted_at IS NULL AND (created_at,id)>(?,?) "
         "ORDER BY created_at, id LIMIT 26"),
        ("due sort, dated", "idx_todos_due", True,
         "SELECT * FROM todos WHERE project_id=? AND deleted_at IS NULL AND (due_date IS NULL)=0 "
         "AND (due_date,id)>(?,?) ORDER BY due_date, id LIMIT 26"),
        ("due sort, undated", "idx_todos_due", True,
         "SELECT * FROM todos WHERE project_id=? AND deleted_at IS NULL AND (due_date IS NULL)=1 "
         "AND due_date IS NULL AND id>? ORDER BY id LIMIT 26"),
        ("trashed todos", "idx_todos_trash", True,
         "SELECT * FROM todos WHERE project_id=? AND deleted_at IS NOT NULL AND (deleted_at,id)<(?,?) "
         "ORDER BY deleted_at DESC, id DESC LIMIT 26"),
        ("todo purge", "idx_todos_purge", False,
         "DELETE FROM todos WHERE deleted_at IS NOT NULL AND deleted_at<?"),
        ("subtasks", "idx_subtasks_list", True,
         "SELECT * FROM subtasks WHERE todo_id=? AND (position,id)>(?,?) ORDER BY position, id LIMIT 26"),
        ("unsent events", "idx_outbox_unsent", True,
         "SELECT * FROM outbox WHERE sent_at IS NULL AND parked_at IS NULL AND seq>? ORDER BY seq LIMIT 100"),
        ("event retention", "idx_outbox_created_at", False,
         "DELETE FROM outbox WHERE created_at<? AND sent_at IS NOT NULL"),
        ("activity feed", "idx_activity_feed", True,
         "SELECT * FROM activity WHERE project_id=? AND seq<? ORDER BY seq DESC LIMIT 26"),
    ],
}

for service in ("auth", "todo"):
    ups, downs = sections(service)
    db = connect()
    run(db, ups)
    check(bool(objects(db)), f"{service}: up from empty")
    (auth_rules if service == "auth" else todo_rules)(db)
    for label, index, ordered, query in PLANS[service]:
        plan = " | ".join(r[3] for r in db.execute("EXPLAIN QUERY PLAN " + query, [None] * query.count("?")))
        ok = index in plan and not (ordered and "TEMP B-TREE" in plan)
        check(ok, f"{service}: plan, {label}" + ("" if ok else f" -> {plan}"))
    parity(service, db)
    run(db, downs)
    check(not objects(db), f"{service}: down to empty (with data)")
    run(db, ups)
    check(bool(objects(db)), f"{service}: up again")
    check(not db.execute("PRAGMA foreign_key_check").fetchall(), f"{service}: foreign_key_check")

print(f"SQLite {sqlite3.sqlite_version}, {len(failures)} failure(s)")
sys.exit(1 if failures else 0)
