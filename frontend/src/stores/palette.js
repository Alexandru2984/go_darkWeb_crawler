import { ref } from "vue";

/** Whether the command palette is open. Shared by the header button and the
 *  global Ctrl/Cmd+K shortcut. */
export const paletteOpen = ref(false);
