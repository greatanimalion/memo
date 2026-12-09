import type { StoryCharacter } from "@type/book";

export type Importance = StoryCharacter["importance"];

export const IMPORTANCE_OPTIONS: { value: Importance; label: string }[] = [
  { value: "main", label: "主角" },
  { value: "support", label: "配角" },
  { value: "bit", label: "龙套" },
];

export const IMPORTANCE_LABEL: Record<Importance, string> = {
  main: "主角",
  support: "配角",
  bit: "龙套",
};

export const IMPORTANCE_COLOR: Record<Importance, string> = {
  main: "gold",
  support: "blue",
  bit: "default",
};

export const GENDER_OPTIONS = [
  { value: "男", label: "男" },
  { value: "女", label: "女" },
  { value: "其他", label: "其他" },
];
