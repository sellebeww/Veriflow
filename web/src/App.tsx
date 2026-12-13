// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { useCallback, useEffect, useState, type FormEvent } from "react";
import {
  APIError,
  ConsoleAPI,
  errorText,
  type Selection,
  type Zone,
} from "./console/api";
import { emptyDraft, validated } from "./console/draft";
import { ScheduleFields } from "./console/editor-fields";
import { defaultSchedule, scheduleFields, zones } from "./console/time";
import { Workspace } from "./console/workspace";
import { messages as m } from "./i18n";
import {
  Badge,
  Button,
  Card,
  Flash,
  Input,
  Select,
  Table,
} from "./ui/components";
import { Help, Layout } from "./ui/layout";

import { PublicApp, publicRoute } from "./public/app";

function route() {
  return location.hash.slice(1) || "/";
}
export function App({ client }: { client?: ConsoleAPI } = {}) {
  const pathname = publicRoute(location.pathname);
  return pathname ? (
    <PublicApp route={pathname} />
  ) : (
    <ConsoleApp client={client} />
  );
}
function ConsoleApp({ client }: { client?: ConsoleAPI }) {
  const [api] = useState(() => client ?? new ConsoleAPI());
  const [path, setPath] = useState(route);
  const [auth, setAuth] = useState<"pending" | "yes" | "no">("pending");
  const [failure, setFailure] = useState("");
  const [simulation, setSimulation] = useState(false);
  useEffect(() => {
    const change = () => {
      setPath(route());
      requestAnimationFrame(() =>
        document.getElementById("main-content")?.focus(),
      );
    };
    window.addEventListener("hashchange", change);
    return () => window.removeEventListener("hashchange", change);
  }, []);
  useEffect(() => {
    let active = true;
    void api
      .session()
      .then(() => {
        if (active) {
          setAuth("yes");
        }
      })
      .catch(() => {
        if (active) {
          setAuth("no");
        }
      })
      .finally(() => {
        if (active) {
          setSimulation(api.simulation);
        }
      });
    return () => {
      active = false;
    };
  }, [api]);
  const report = useCallback(
    (e: unknown) => {
      setSimulation(api.simulation);
      if (
        e instanceof APIError &&
        (e.code === "unauthenticated" || e.code === "csrf")
      ) {
        setAuth("no");
        setFailure(m.sessionExpired);
      }
      return errorText(e);
    },
    [api],
  );
  const logout = async () => {
    try {
      await api.logout();
      setAuth("no");
      setFailure("");
      location.hash = "/";
    } catch (e) {
      setFailure(report(e));
    }
  };
  const help = path === "/bantuan";
  const match = /^\/seleksi\/([A-Za-z0-9_-]+)$/.exec(path);
  return (
    <Layout
      admin={auth === "yes"}
      help={help}
      simulation={simulation}
      logout={auth === "yes" ? () => void logout() : undefined}
    >
      <div className="stack">
        {failure && <Flash tone="bad">{failure}</Flash>}
        {help ? (
          <Help />
        ) : auth === "pending" ? (
          <p role="status">{m.loading}</p>
        ) : auth === "no" ? (
          <Auth
            api={api}
            report={report}
            onLogin={() => {
              setAuth("yes");
              setFailure("");
              setSimulation(api.simulation);
            }}
          />
        ) : path === "/baru" ? (
          <Create api={api} report={report} />
        ) : match ? (
          <Workspace key={match[1]} id={match[1]} api={api} report={report} />
        ) : (
          <Selections api={api} report={report} />
        )}
      </div>
    </Layout>
  );
}
function Auth({
  api,
  report,
  onLogin,
}: {
  api: ConsoleAPI;
  report: (e: unknown) => string;
  onLogin: () => void;
}) {
  const [register, setRegister] = useState(false);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [note, setNote] = useState("");
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setNote("");
    setFailure("");
    try {
      if (register) {
        await api.register({ email, password });
        setRegister(false);
        setNote(m.signupDone);
        setPassword("");
      } else {
        await api.login({ email, password });
        onLogin();
      }
    } catch (error) {
      setFailure(report(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="auth-grid">
      <header className="page-title auth-intro">
        <p className="overline">{m.console}</p>
        <h1>{register ? m.signUp : m.signIn}</h1>
        <p>{m.authIntro}</p>
      </header>
      <Card>
        <form className="stack" onSubmit={submit}>
          <Input
            type="email"
            autoComplete="username"
            label={m.email}
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
          <Input
            type="password"
            autoComplete={register ? "new-password" : "current-password"}
            minLength={12}
            maxLength={256}
            label={m.password}
            required
            hint={register ? m.passwordHint : undefined}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          {note && <Flash>{note}</Flash>}
          {failure && <Flash tone="bad">{failure}</Flash>}
          <div className="actions">
            <Button type="submit" disabled={busy}>
              {register ? m.signUp : m.signIn}
            </Button>
            <Button
              variant="ghost"
              disabled={busy}
              onClick={() => {
                setRegister(!register);
                setFailure("");
                setNote("");
                setPassword("");
              }}
            >
              {register ? m.signIn : m.signUp}
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}

function Selections({
  api,
  report,
}: {
  api: ConsoleAPI;
  report: (e: unknown) => string;
}) {
  const [rows, setRows] = useState<Selection[]>();
  const [failure, setFailure] = useState("");
  const [retry, refresh] = useState(0);
  const [more, setMore] = useState(false);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let active = true;
    void api
      .selections()
      .then((result) => {
        if (active) {
          setRows(result);
          setMore(result.length === 100);
          setFailure("");
        }
      })
      .catch((e) => {
        if (active) {
          setFailure(report(e));
        }
      });
    return () => {
      active = false;
    };
  }, [api, report, retry]);
  async function next() {
    setBusy(true);
    try {
      const result = await api.selections(rows?.at(-1)?.id);
      setRows((previous) => [...(previous ?? []), ...result]);
      setMore(result.length === 100);
    } catch (e) {
      setFailure(report(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="stack">
      <header className="list-heading page-title">
        <div>
          <p className="overline">{m.console}</p>
          <h1>{m.selectionList}</h1>
          <p>{m.selectIntro}</p>
        </div>
        <a className="button button-primary" href="#/baru">
          {m.create}
        </a>
      </header>
      {failure && (
        <Flash tone="bad">
          {failure}
          <Button variant="ghost" onClick={() => refresh((n) => n + 1)}>
            {m.retry}
          </Button>
        </Flash>
      )}
      <Card className="list-card">
        {!rows ? (
          <p role="status">{failure ? null : m.loading}</p>
        ) : rows.length === 0 ? (
          <p className="empty">{m.empty}</p>
        ) : (
          <Table label={m.selectionList} headers={[m.name, m.slug, m.stages]}>
            {rows.map((s) => (
              <tr key={s.id}>
                <td>
                  <a href={`#/seleksi/${s.id}`}>{s.name}</a>
                </td>
                <td>
                  <code>{s.slug}</code>
                </td>
                <td>
                  <Badge
                    tone={
                      s.status === "executed"
                        ? "good"
                        : s.status === "awaiting_randomness"
                          ? "wait"
                          : "neutral"
                    }
                  >
                    {m[s.status]}
                  </Badge>
                </td>
              </tr>
            ))}
          </Table>
        )}
      </Card>
      {more && (
        <div className="actions">
          <Button
            variant="secondary"
            disabled={busy}
            onClick={() => void next()}
          >
            {m.nextPage}
          </Button>
        </div>
      )}
    </div>
  );
}

function Create({
  api,
  report,
}: {
  api: ConsoleAPI;
  report: (e: unknown) => string;
}) {
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [zone, setZone] = useState<Zone>("Asia/Jakarta");
  const [schedule, setSchedule] = useState(() =>
    defaultSchedule("Asia/Jakarta"),
  );
  const [failure, setFailure] = useState("");
  const [id, setID] = useState("");
  const [busy, setBusy] = useState(false);
  const { opens_at, closes_at, verification_closes_at } = scheduleFields(
    schedule,
    zone,
  );
  const valid = opens_at < closes_at && closes_at < verification_closes_at;
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!valid || !name.trim()) {
      return;
    }
    setBusy(true);
    setFailure("");
    let selection: Selection | undefined;
    try {
      selection = id
        ? await api.selection(id)
        : await api.create({ name, slug, time_zone: zone });
      setID(selection.id);
      const { rules } = validated(emptyDraft(schedule), selection);
      if (!rules) {
        throw new APIError("invalid_input");
      }
      await api.save(selection.id, rules);
      location.hash = "/seleksi/" + selection.id;
    } catch (error) {
      setFailure(report(error));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="create-page stack">
      <a className="back-link" href="#/">
        {m.back}
      </a>
      <header className="page-title">
        <h1>{m.create}</h1>
        <p>{m.createIntro}</p>
      </header>
      <Card>
        <form className="stack" onSubmit={submit}>
          <div className="grid">
            <Input
              label={m.name}
              required
              disabled={!!id}
              maxLength={128}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <Input
              label={m.slug}
              required
              disabled={!!id}
              maxLength={64}
              pattern="[a-z0-9\x2D]+"
              hint={m.slugHint}
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
            />
          </div>
          <Select
            label={m.zone}
            disabled={!!id}
            value={zone}
            onChange={(e) => setZone(e.target.value as Zone)}
          >
            {zones.map((z) => (
              <option key={z} value={z}>
                {m.zones[z]}
              </option>
            ))}
          </Select>
          <ScheduleFields
            schedule={schedule}
            zone={zone}
            update={setSchedule}
            error={() => (valid ? undefined : m.scheduleInvalid)}
          />
          {failure && <Flash tone="bad">{failure}</Flash>}
          {id && <a href={`#/seleksi/${id}`}>{m.editor}</a>}
          <div className="actions">
            <Button type="submit" disabled={busy || !valid}>
              {m.create}
            </Button>
            <a href="#/" className="button button-ghost">
              {m.cancel}
            </a>
          </div>
        </form>
      </Card>
    </div>
  );
}
