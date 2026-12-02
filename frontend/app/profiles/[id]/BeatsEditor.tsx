"use client";

import { useEffect, useState } from "react";
import { Alert, App, Button, Collapse, Input, InputNumber, Typography } from "antd";
import { translatePrompt } from "@/lib/api";
import { hasThaiLetters } from "@/lib/promptPair";
import { BEAT_LIMITS, beatsTotal, fitBeatsToSay, sayOverflows, saySeconds, type Beat, type BeatRules } from "@/lib/beats";

const shorten = (s: string, n: number) => {
  const flat = s.replace(/\s+/g, " ").trim();
  return flat.length > n ? `${flat.slice(0, n - 1)}…` : flat;
};

/**
 * The motion of a shot told as BEATS: an ordered list of (prompt, seconds) that ONE clip cuts between
 * (Kling 4.0 multi_prompt, one starting picture). The first beat starts from the picture; a later
 * beat may "Cut to" another view that is not in the picture. The shot's length is the beats added up.
 * Each beat has the owner's Thai and the English the model receives (a button translates the Thai).
 */
export default function BeatsEditor({
  beats,
  onChange,
  onBackToOrdinary,
  disabled,
  spokenLines,
  showEnglish,
  rules = BEAT_LIMITS,
}: {
  beats: Beat[];
  onChange: (next: Beat[]) => void;
  /** Turns the shot back into an ordinary one (its beats become the single motion prompt). */
  onBackToOrdinary: () => void;
  disabled?: boolean;
  /** The model speaks lines (Gemini Omni): each beat gets a box for what the person says. */
  spokenLines?: boolean;
  /** The "ดูการแปล" switch of the Prompts panel: opens (true) or folds (false) every English box. */
  showEnglish?: boolean;
  /** The video model's own limits (Gemini Omni takes more, shorter parts than Kling 4.0). */
  rules?: BeatRules;
}) {
  const { message } = App.useApp();
  const [translating, setTranslating] = useState<number | null>(null);
  // Which beats have their English open. Folded by default; the panel switch sets all of them.
  const [open, setOpen] = useState<Record<number, boolean>>({});
  useEffect(() => {
    if (showEnglish === undefined) return;
    setOpen(Object.fromEntries(beats.map((_, i) => [i, showEnglish])));
    // Only when the switch is flipped, not on every keystroke in a beat.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [showEnglish]);
  const total = beatsTotal(beats);

  const set = (i: number, patch: Partial<Beat>) => onChange(beats.map((b, j) => (j === i ? { ...b, ...patch } : b)));

  async function translate(i: number) {
    const th = beats[i].promptTh.trim();
    if (th === "") return;
    setTranslating(i);
    try {
      const r = await translatePrompt({ kind: "motion", direction: "toEnglish", text: th });
      set(i, { prompt: r.text });
    } catch (err) {
      message.error(err instanceof Error ? err.message : "The translation failed.");
    } finally {
      setTranslating(null);
    }
  }

  // Gives every beat the seconds its spoken line needs (the clip keeps its length), or says the lines are too long.
  function fitToLines() {
    const r = fitBeatsToSay(beats, rules.minSeconds);
    if (r.beats) {
      onChange(r.beats);
      message.success("ปรับเวลาแต่ละจังหวะให้พอดีกับบทพูดแล้ว ความยาวรวมเท่าเดิม");
    } else {
      message.warning(
        `บทพูดทั้งหมดต้องใช้ราว ${r.needed} วินาที แต่คลิปมี ${r.total} วินาที ตัดบทพูดให้สั้นลง (รวมไม่เกิน ≈ ${Math.max(0, Math.floor((r.total - beats.length * 0.3) * 11))} ตัวอักษร) ${r.total < rules.maxTotal ? "หรือเพิ่มเวลาให้จังหวะ" : ""}`,
      );
    }
  }

  // The translate button: under the Thai box while the panel switch "ดูการแปล" is on, otherwise inside the fold.
  const translateRow = (i: number, th: string) => (
    <div style={{ display: "flex", gap: 8, alignItems: "center", margin: "6px 0" }}>
      <Button size="small" loading={translating === i} disabled={disabled || th.trim() === ""} onClick={() => void translate(i)}>
        แปลเป็นอังกฤษ
      </Button>
    </div>
  );

  return (
    <div style={{ marginTop: 12 }}>
      <Typography.Text strong>จังหวะของคลิป · Beats</Typography.Text>
      <Typography.Paragraph type="secondary" style={{ margin: "2px 0 8px", fontSize: 12 }}>
        คลิปเดียว ตัดต่อระหว่างจังหวะเอง (Kling 4.0) จังหวะแรกเริ่มจากรูปเริ่มต้น จังหวะถัดไปเขียนว่า “Cut to …” แล้วบอกมุมกล้องใหม่และสิ่งที่เห็น
        ไม่ต้องมีรูปของมุมนั้น ความยาวช็อต = ผลรวมของทุกจังหวะ ({total} วินาที) ไม่ใช้ภาพจบ
      </Typography.Paragraph>
      <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
        {beats.map((b, i) => {
          const englishThai = hasThaiLetters(b.prompt);
          return (
            <div
              key={i}
              style={{ border: "1px solid var(--acmp-dashed, #d9d9d9)", borderRadius: 8, padding: 8 }}
            >
              <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap", marginBottom: 6 }}>
                <Typography.Text strong>จังหวะ {i + 1}</Typography.Text>
                <InputNumber
                  size="small"
                  min={rules.minSeconds}
                  max={rules.maxSeconds}
                  value={b.seconds}
                  disabled={disabled}
                  onChange={(v) => set(i, { seconds: typeof v === "number" ? Math.round(v) : rules.minSeconds })}
                  suffix="วินาที"
                  aria-label={`Seconds of beat ${i + 1}`}
                />
                {beats.length > rules.min && (
                  <Button size="small" type="text" danger disabled={disabled} onClick={() => onChange(beats.filter((_, j) => j !== i))}>
                    ลบจังหวะนี้
                  </Button>
                )}
              </div>
              <Input.TextArea
                aria-label={`Beat ${i + 1}, Thai`}
                placeholder="ไทย: เช่น ตัดไปกล้องต่ำในอ่าง มองขึ้นเห็นหน้าหมีชะโงกลงมา"
                value={b.promptTh}
                disabled={disabled}
                autoSize={{ minRows: 1, maxRows: 5 }}
                onChange={(e) => set(i, { promptTh: e.target.value })}
              />
              {showEnglish && translateRow(i, b.promptTh)}
              {/* The English the model receives is folded under the Thai, like a picture prompt's; the
                  fold's title keeps a preview and flags a problem, so nothing sent is hidden. */}
              {showEnglish !== false && (
              <Collapse
                size="small"
                ghost
                activeKey={open[i] ? ["en"] : []}
                onChange={(keys) => setOpen((o) => ({ ...o, [i]: keys.length > 0 }))}
                items={[
                  {
                    key: "en",
                    label: (
                      <span style={{ fontSize: 12 }}>
                        การแปลเป็นอังกฤษ · English sent to the AI ·{" "}
                        <Typography.Text type={englishThai ? "danger" : "secondary"} style={{ fontSize: 12 }}>
                          {b.prompt.trim() === "" ? "(none yet)" : shorten(b.prompt, 80)}
                        </Typography.Text>
                        {englishThai && (
                          <Typography.Text type="danger" style={{ fontSize: 12 }}>
                            {" "}
                            · ต้องแปลก่อน
                          </Typography.Text>
                        )}
                      </span>
                    ),
                    children: (
                      <>
                        {!showEnglish && translateRow(i, b.promptTh)}
                        <Input.TextArea
                          aria-label={`Beat ${i + 1}, English`}
                          value={b.prompt}
                          disabled={disabled}
                          status={englishThai ? "error" : undefined}
                          autoSize={{ minRows: 1, maxRows: 6 }}
                          onChange={(e) => set(i, { prompt: e.target.value })}
                        />
                        {englishThai && (
                          <Typography.Text type="danger" style={{ fontSize: 12 }}>
                            ช่อง English มีตัวอักษรไทย กด “แปลเป็นอังกฤษ” หรือพิมพ์เป็นอังกฤษ
                          </Typography.Text>
                        )}
                      </>
                    ),
                  },
                ]}
              />
              )}
              {spokenLines && (
                <div style={{ marginTop: 6 }}>
                  <Input
                    aria-label={`Beat ${i + 1}, spoken line`}
                    prefix="🗣 พูด"
                    placeholder="บทพูดภาษาไทยในจังหวะนี้ (เว้นว่าง = ไม่พูด) เขียนตัวเลขเป็นคำไทย"
                    value={b.say ?? ""}
                    maxLength={200}
                    disabled={disabled}
                    status={/[0-9]/.test(b.say ?? "") ? "error" : undefined}
                    onChange={(e) => set(i, { say: e.target.value })}
                  />
                  {/[0-9]/.test(b.say ?? "") && (
                    <Typography.Text type="danger" style={{ fontSize: 12 }}>
                      มีตัวเลขในบทพูด เขียนเป็นคำไทย เช่น ร้อยเจ็ดสิบสี่บาท เพื่อให้เสียงอ่านถูก
                    </Typography.Text>
                  )}
                  {(b.say ?? "").trim() !== "" && (
                    <Typography.Text type={sayOverflows(b) ? "danger" : "secondary"} style={{ display: "block", fontSize: 12 }}>
                      {[...(b.say ?? "").replace(/\s+/g, "")].length} ตัวอักษร ≈ {saySeconds(b.say).toFixed(1)} วินาที
                      {sayOverflows(b) ? ` แต่จังหวะนี้มี ${b.seconds} วินาที พูดไม่ทัน` : ""}
                    </Typography.Text>
                  )}
                </div>
              )}
            </div>
          );
        })}
      </div>
      {spokenLines && beats.some(sayOverflows) && (
        <Alert
          type="warning"
          showIcon
          style={{ marginTop: 8 }}
          title="บทพูดบางจังหวะยาวเกินเวลาของจังหวะ เสียงจะถูกตัดหรือพูดรัว (คนพูดได้ราว 11 ตัวอักษรต่อวินาที)"
          action={
            <Button size="small" disabled={disabled} onClick={fitToLines}>
              ปรับเวลาตามบทพูด
            </Button>
          }
        />
      )}
      <div style={{ display: "flex", gap: 8, marginTop: 8, flexWrap: "wrap" }}>
        <Button
          size="small"
          disabled={disabled || beats.length >= rules.max || total + rules.minSeconds > rules.maxTotal}
          onClick={() => onChange([...beats, { prompt: "", promptTh: "", seconds: 4 }])}
        >
          + เพิ่มจังหวะ ({beats.length}/{rules.max})
        </Button>
        <Button size="small" type="text" disabled={disabled} onClick={onBackToOrdinary}>
          กลับเป็นคลิปปกติ (ไม่ตัดมุม)
        </Button>
      </div>
    </div>
  );
}
