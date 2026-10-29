/** Illustrative only — not real user activity.
 *  Aceternity world-map demo defaults (6) + Tokyo↔Sydney.
 */
export const illustrativeMapDots = [
  {
    start: { lat: 64.2008, lng: -149.4937, label: "Illustrative" }, // Alaska
    end: { lat: 34.0522, lng: -118.2437, label: "Illustrative" }, // Los Angeles
  },
  {
    start: { lat: 64.2008, lng: -149.4937, label: "Illustrative" }, // Alaska
    end: { lat: -15.7975, lng: -47.8919, label: "Illustrative" }, // Brasília
  },
  {
    start: { lat: -15.7975, lng: -47.8919, label: "Illustrative" }, // Brasília
    end: { lat: 38.7223, lng: -9.1393, label: "Illustrative" }, // Lisbon
  },
  {
    start: { lat: 51.5074, lng: -0.1278, label: "Illustrative" }, // London
    end: { lat: 28.6139, lng: 77.209, label: "Illustrative" }, // New Delhi
  },
  {
    start: { lat: 28.6139, lng: 77.209, label: "Illustrative" }, // New Delhi
    end: { lat: 43.1332, lng: 131.9113, label: "Illustrative" }, // Vladivostok
  },
  {
    start: { lat: 28.6139, lng: 77.209, label: "Illustrative" }, // New Delhi
    end: { lat: -1.2921, lng: 36.8219, label: "Illustrative" }, // Nairobi
  },
  {
    start: { lat: 35.6762, lng: 139.6503, label: "Illustrative" }, // Tokyo
    end: { lat: -33.8688, lng: 151.2093, label: "Illustrative" }, // Sydney
  },
];

export const permissionsPreview = {
  roles: [
    { name: "Owner", access: "Full control", active: true },
    { name: "Moderator", access: "Moderate · manage channels", active: true },
    { name: "Member", access: "Participate in open channels", active: false },
  ],
  channels: [
    { name: "#general", visibility: "Public" },
    { name: "#build-in-public", visibility: "Members" },
    { name: "#leadership", visibility: "Private" },
  ],
  toggles: [
    { label: "Invite members", enabled: true },
    { label: "Create channels", enabled: false },
    { label: "Manage roles", enabled: false },
  ],
};
