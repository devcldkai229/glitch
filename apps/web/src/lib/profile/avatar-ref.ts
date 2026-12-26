/**
 * One string says which avatar a person has, so it travels through every
 * profile shape (`avatarSeed`) unchanged: a DiceBear seed, or the URL of the
 * uploaded image. Null means neither: the initials are drawn. Seeds come from
 * a fixed list in Identity, so a seed can never look like a URL.
 */
const UPLOADED = "/api/avatar/";

export type AvatarWire = {
  id: string;
  avatar_kind?: string | null;
  avatar_seed?: string | null;
  avatar_object_key?: string | null;
};

export function avatarRef(p: AvatarWire): string | null {
  if (p.avatar_kind === "OBJECT") {
    const key = p.avatar_object_key;
    // The file name is new on every upload, so it versions the URL.
    return key ? `${UPLOADED}${p.id}?v=${encodeURIComponent(key.slice(key.lastIndexOf("/") + 1))}` : null;
  }
  return p.avatar_kind === "DICEBEAR" ? (p.avatar_seed ?? null) : null;
}

/** The uploaded image's URL, or null when `ref` is a DiceBear seed. */
export function uploadedAvatar(ref: string | null | undefined): string | null {
  return ref?.startsWith(UPLOADED) ? ref : null;
}
