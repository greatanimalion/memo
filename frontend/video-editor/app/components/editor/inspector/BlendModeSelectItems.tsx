// @ts-nocheck
import { BLEND_MODE_GROUPS, getBlendModeName } from "@openreel/core";

/** Blend mode menu entries grouped like Premiere: Normal, Darken, Lighten, Contrast, Inversion, Component. */
export const blendModeOptions = BLEND_MODE_GROUPS.map((group) => ({
  label: group.label,
  options: group.modes.map((mode) => ({ value: mode, label: getBlendModeName(mode) })),
}));
