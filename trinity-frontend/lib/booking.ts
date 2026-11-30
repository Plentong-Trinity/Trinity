import { getToken } from "@/lib/auth"

const API_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080"

const venueNamesById: Record<string, string> = {
  Park: "Parking Lot",
  CN: "Canteen",
  M: "St. Mary",
  n: "St. Mary",
  H1: "Hall 1",
  H2: "Hall 2",
  T: "Toilet",
  SCT: "Sanctuary",
  PH: "Parish House",
  "1": "Room 1",
  "2": "Room 2",
  "3": "Room 3",
  "4": "Room 4",
  "5": "Room 5",
  "6": "Room 6",
  "7": "Room 7",
  "8": "Room 8",
  "9": "Room 9",
  "10": "Room 10",
  "11": "Room 11",
  "12": "Room 12",
}

export function formatVenueNames(value: string): string {
  return value
    .split(",")
    .map((venueId) => {
      const trimmedId = venueId.trim()
      return venueNamesById[trimmedId] ?? trimmedId
    })
    .join(", ")
}

const adminVenueNamesById: Record<string, string> = {
  H1: "H1",
  H2: "H2",
  "1": "R1",
  "2": "R2",
  "3": "R3",
  "4": "R4",
  "5": "R5",
  "6": "R6",
  "7": "R7",
  "8": "R8",
  "9": "R9",
  "10": "R10",
  "11": "R11",
  "12": "R12",
}

export function formatAdminVenueNames(value: string): string {
  return value
    .split(",")
    .map((venueId) => {
      const trimmedId = venueId.trim()
      return adminVenueNamesById[trimmedId] ?? venueNamesById[trimmedId] ?? trimmedId
    })
    .join(", ")
}

export interface BookingPayload {
  name: string
  phone: string
  pax: number
  room: string[]
  department: string
  description: string
  start_on: string
  end_on: string
}

export interface BookingResponse {
  message: string
  booking_id: string
  notification_error?: string
  data: {
    name: string
    phone: string
    pax: number
    room: string[]
    department: string
    description: string
    start_on: string
    end_on: string
  }
}

export interface UserBookingRecord {
  id: string
  requester: string
  ministry: string
  room: string
  date: string
  end_date?: string
  time: string
  purpose: string
  participants: number
  status: string
  denial_reason?: string
}

export type BookingPayloadInput = Omit<BookingPayload, "created_at"> & {
  start_on: string | Date
  end_on: string | Date
}

function toIsoString(value: string | Date): string {
  if (value instanceof Date) {
    return value.toISOString()
  }

  return new Date(value).toISOString()
}

export function normalizeBookingPayload(input: BookingPayloadInput): BookingPayload {
  const roomList = Array.isArray(input.room)
    ? input.room.map((value) => value.trim()).filter(Boolean)
    : [String(input.room || "").trim()].filter(Boolean)

  return {
    name: input.name.trim(),
    phone: input.phone.trim(),
    pax: Number(input.pax),
    room: roomList,
    department: input.department.trim(),
    description: input.description.trim(),
    start_on: toIsoString(input.start_on),
    end_on: toIsoString(input.end_on),
  }
}

export async function createBooking(payload: BookingPayloadInput): Promise<BookingResponse> {
  const normalizedPayload = normalizeBookingPayload(payload)
  const token = getToken()

  if (!token) {
    throw new Error("Authentication required. Please log in again.")
  }

  const response = await fetch(`${API_URL}/api/bookings`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "Authorization": `Bearer ${token}`,
    },
    body: JSON.stringify(normalizedPayload),
  })


  const data = (await response.json().catch(() => ({}))) as Partial<BookingResponse> & { error?: string }

  if (!response.ok) {
    throw new Error(data.error || "Failed to create booking")
  }

  return data as BookingResponse
}

export async function getMyBookings(): Promise<UserBookingRecord[]> {
  const token = getToken()

  if (!token) {
    throw new Error("Authentication required. Please log in again.")
  }

  const response = await fetch(`${API_URL}/api/bookings`, {
    headers: {
      "Authorization": `Bearer ${token}`,
    },
  })
  const data = (await response.json().catch(() => ({}))) as UserBookingRecord[] | { error?: string }

  if (!response.ok) {
    throw new Error("error" in data ? data.error || "Failed to load bookings" : "Failed to load bookings")
  }

  return Array.isArray(data) ? data : []
}

export async function deleteMyBooking(bookingId: string): Promise<void> {
  const token = getToken()

  if (!token) {
    throw new Error("Authentication required. Please log in again.")
  }

  const response = await fetch(`${API_URL}/api/bookings/${encodeURIComponent(bookingId)}`, {
    method: "DELETE",
    headers: {
      "Authorization": `Bearer ${token}`,
    },
  })
  const data = (await response.json().catch(() => ({}))) as { error?: string }

  if (!response.ok) {
    throw new Error(data.error || "Failed to delete booking")
  }
}
