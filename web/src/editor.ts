import { closeBrackets, closeBracketsKeymap } from "@codemirror/autocomplete";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { bracketMatching, HighlightStyle, indentOnInput, indentUnit, syntaxHighlighting } from "@codemirror/language";
import { Compartment, EditorState, type Extension } from "@codemirror/state";
import { drawSelection, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers } from "@codemirror/view";
import { tags } from "@lezer/highlight";

// Each mode is a separate file that is only loaded when its language is used.
const modes: Record<string, () => Promise<Extension>> = {
  python: async () => (await import("@codemirror/lang-python")).python(),
  javascript: async () => (await import("@codemirror/lang-javascript")).javascript(),
  c: async () => (await import("@codemirror/lang-cpp")).cpp(),
  cpp: async () => (await import("@codemirror/lang-cpp")).cpp(),
};

// Colors are CSS variables, so the theme can change without touching the editor.
const theme = EditorView.theme({
  "&": { height: "100%", color: "var(--ink)", fontSize: "var(--code-size)" },
  // The page draws the focus ring, because the gutter would cover this one.
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": { fontFamily: "var(--mono)", lineHeight: "1.5" },
  ".cm-content": { caretColor: "var(--ink)", padding: "8px 0" },
  ".cm-cursor": { borderLeftColor: "var(--ink)" },
  ".cm-gutters": { color: "var(--muted)", backgroundColor: "var(--bg)", border: "none", paddingLeft: "6px" },
  ".cm-activeLine, .cm-activeLineGutter": { backgroundColor: "var(--panel)" },
  // The active line is painted above the selection, so it must not hide it.
  ".cm-activeLine": { backgroundColor: "color-mix(in srgb, var(--muted) 9%, transparent)" },
  "& > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, &.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground": {
    background: "var(--selection)",
  },
  "&.cm-focused .cm-matchingBracket": { backgroundColor: "var(--selection)" },
});

const highlighting = HighlightStyle.define([
  { tag: [tags.keyword, tags.processingInstruction, tags.modifier], color: "var(--syn-keyword)" },
  { tag: [tags.string, tags.special(tags.string), tags.regexp], color: "var(--syn-string)" },
  { tag: [tags.number, tags.bool, tags.null], color: "var(--syn-number)" },
  { tag: [tags.function(tags.variableName), tags.function(tags.propertyName), tags.typeName, tags.className], color: "var(--syn-name)" },
  { tag: tags.comment, color: "var(--muted)", fontStyle: "italic" },
]);

export class Editor {
  private readonly view: EditorView;
  private readonly mode = new Compartment();
  // One state per language keeps its undo history and cursor.
  private readonly states = new Map<string, EditorState>();
  private readonly onChange: () => void;
  private language = "";

  constructor(host: HTMLElement, onChange: () => void) {
    this.onChange = onChange;
    // In a shadow root CodeMirror uses constructed style sheets instead of a
    // <style> element, which the Content-Security-Policy would block.
    this.view = new EditorView({ parent: host.attachShadow({ mode: "open" }) });
  }

  get text(): string {
    return this.view.state.doc.toString();
  }

  /** Shows a language. initial is used the first time only. */
  show(language: string, initial: string): void {
    if (this.language) this.states.set(this.language, this.view.state);
    this.language = language;
    this.view.setState(this.states.get(language) ?? this.createState(initial));
    modes[language]?.().then(
      (mode) => {
        if (this.language === language) this.view.dispatch({ effects: this.mode.reconfigure(mode) });
      },
      () => {}, // Without the mode the editor still works, only without colors.
    );
  }

  private createState(doc: string): EditorState {
    return EditorState.create({
      doc,
      extensions: [
        this.mode.of([]),
        lineNumbers(),
        highlightActiveLine(),
        highlightActiveLineGutter(),
        drawSelection(),
        history(),
        bracketMatching(),
        closeBrackets(),
        indentOnInput(),
        indentUnit.of("    "),
        syntaxHighlighting(highlighting),
        theme,
        EditorView.contentAttributes.of({ "aria-label": "Code editor. Press Escape, then Tab to leave." }),
        EditorView.updateListener.of((update) => {
          if (update.docChanged) this.onChange();
        }),
        keymap.of([...closeBracketsKeymap, ...defaultKeymap, ...historyKeymap, indentWithTab]),
      ],
    });
  }
}
