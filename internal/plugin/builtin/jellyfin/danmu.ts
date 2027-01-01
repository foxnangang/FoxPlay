// Danmaku for what FoxJellyfin plays.

import { DanmakuItem, fetchMediaItemDanmaku } from "foxplay:kit/danmu";
import { JellyfinItem, JellyfinPrefs } from "./api.ts";

export async function fetchDanmakuForItem(item: JellyfinItem, prefs: JellyfinPrefs): Promise<DanmakuItem[]> {
  return prefs.danmuEnabled ? fetchMediaItemDanmaku(prefs.danmuApi, item) : [];
}
