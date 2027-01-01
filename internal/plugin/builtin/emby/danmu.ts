// Danmaku for what FoxEmby plays.

import { DanmakuItem, fetchMediaItemDanmaku } from "foxplay:kit/danmu";
import { EmbyItem, EmbyPrefs } from "./api.ts";

export async function fetchDanmakuForItem(item: EmbyItem, prefs: EmbyPrefs): Promise<DanmakuItem[]> {
  return prefs.danmuEnabled ? fetchMediaItemDanmaku(prefs.danmuApi, item) : [];
}
