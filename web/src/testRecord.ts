// A sample answer of GET /api/cases/record, used by the tests of the action screens.
import type { CaseRecord } from "./record";

export const HASH = "ab".repeat(32);
export const HASH2 = "cd".repeat(32);
const condition = { power: "off", isolation: "shielded_bag", battery: 40, photographs: [{ alg: "SHA-256", sha256: HASH }] };

export const submitted: CaseRecord = {
  case_ref: "318/2026", title: "Threat messages", status: "submitted", on_hold: false,
  priority_requested: "urgent", priority_reason: "Threat to a witness", returned: [],
  registration: {
    block: 7, mine: false,
    data: {
      case: {
        registered_on: "2026-12-08", unit: "Cyber Cell", offence: "Threat messages", exam_required: "Messages",
        police_station: "Sector 17", court: "JMIC", sections: ["BNS 351", "IT Act 66"], pending_before_2024_07_01: false,
        priority_requested: "urgent", priority_reason: "Threat to a witness", fir: { no: "31", date: "2026-12-01" },
      },
      documents: [{ kind: "request_letter", name: "letter.pdf", sha256: HASH, alg: "SHA-256" }],
      items: [
        { mark: "A", type: "mobile", make: "Acme", model: "X1", seal_no: "S-1", seized_at: "2026-12-07T16:05:00+05:30", seized_place: "Flat 4", seized_by: "SI Rao", type_fields: {}, condition_seized: condition, lock_held: true },
        { mark: "B", type: "digital_files", seal_no: "S-2", seized_at: "2026-12-07T11:00:00Z", seized_place: "Bank", seized_by: "SI Rao", type_fields: {}, condition_seized: condition, lock_held: false },
      ],
    },
  },
  items: [
    { mark: "A", type: "mobile", description: "Mobile phone, Acme X1", status: "registered", seal_no: "S-1", analyst: "", mine: false },
    { mark: "B", type: "digital_files", description: "Digital files", status: "registered", seal_no: "S-2", analyst: "", mine: false },
  ],
};
