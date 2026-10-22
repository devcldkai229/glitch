export type InterestId = "technology" | "gaming" | "artificial-intelligence";

export type Interest = {
  id: InterestId;
  label: string;
  description: string;
  accent: string;
  pattern: "grid" | "layers" | "network";
};

export const interests: Interest[] = [
  {
    id: "technology",
    label: "Technology",
    description: "Systems, tools, and the craft of building.",
    accent: "#7EB6FF",
    pattern: "grid",
  },
  {
    id: "gaming",
    label: "Gaming",
    description: "Sessions, studios, and shared play.",
    accent: "#9AE6B4",
    pattern: "layers",
  },
  {
    id: "artificial-intelligence",
    label: "Artificial Intelligence",
    description: "Models, methods, and thoughtful experimentation.",
    accent: "#C4B5FD",
    pattern: "network",
  },
];
