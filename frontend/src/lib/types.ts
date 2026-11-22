export type Status = 'online' | 'offline' | 'degraded' | 'unknown' | 'unmonitored'
export type Role = 'admin' | 'operator' | 'viewer'
export type Occupancy = 'occupied' | 'free' | 'link_down' | 'faulty' | 'reserved' | 'unknown'
export type Severity = 'critical' | 'high' | 'medium' | 'low' | 'info'

export interface Me {
  id: number
  username: string
  role: Role
  mfa_enabled: boolean
  must_change_password: boolean
  csrf: string
}

export interface Paged<T> {
  items: T[]
  total: number
}

export interface Device {
  id: number
  name: string
  type: string
  ip: string | null
  mac: string | null
  vendor: string | null
  model: string | null
  firmware: string | null
  serial: string | null
  building_id: number | null
  floor_id: number | null
  room_id: number | null
  pos_x: number | null
  pos_z: number | null
  monitoring_enabled: boolean
  monitor_icmp: boolean
  monitor_snmp: boolean
  snmp_port: number
  credential_id: number | null
  tcp_ports: number[]
  poll_interval_sec: number
  criticality: string
  is_simulated: boolean
  approval: 'approved' | 'pending' | 'rejected'
  status: Status
  last_seen: string | null
  last_rtt_ms: number | null
  last_loss: number | null
  sys_name: string | null
  sys_descr: string | null
  uptime_sec: number | null
  cpu: number | null
  mem: number | null
  discovered_at: string | null
  updated_at: string
  floor_level: number | null
  floor_name: string | null
  room_number: string | null
  building_name: string | null
  mount_h: number | null
  heading_deg: number | null
  fov_deg: number | null
  range_m: number | null
  tilt_deg: number | null
  monitor_source: 'native' | 'zabbix' | 'both'
  zabbix_hostid: string | null
  mac_source: 'manual' | 'arp' | 'zabbix' | 'discovery' | null
}

export interface Building {
  id: number
  name: string
  address: string | null
  width: number
  depth: number
  model_file: string | null
  is_simulated: boolean
  floors: number
  devices: number
}

export interface Floor {
  id: number
  building_id: number
  level: number
  name: string
  height: number
  rooms: number
  devices: number
}

export interface Room {
  id: number
  floor_id: number
  number: string
  name: string | null
  department: string | null
  kind: RoomKind
  x: number
  z: number
  w: number
  d: number
  devices: number
}

export type RoomKind =
  | 'production' | 'warehouse' | 'cold_storage' | 'packaging' | 'loading' | 'lab' | 'canteen'
  | 'office' | 'server' | 'technical' | 'corridor' | 'other'

export type ShapeKind = 'wall' | 'column' | 'machine' | 'conveyor' | 'rack' | 'door' | 'label' | 'dock_in' | 'dock_out' | 'entrance' | 'exit' | 'stairs'

export interface Shape {
  id?: number
  kind: ShapeKind
  points?: [number, number][] | null
  x: number
  z: number
  w: number
  d: number
  h: number
  rotation: number
  thickness: number
  label: string | null
  color: string | null
}

export interface SceneDevice {
  id: number
  name: string
  type: string
  status: Status
  x: number
  z: number
  room_id: number | null
  sim: boolean
  ip: string | null
  mount_h: number | null
  heading: number | null
  fov: number | null
  range: number | null
}

export interface SceneLink {
  a: number
  b: number
  b_port: string | null
  source: 'manual' | 'lldp' | 'fdb'
}

export interface Hop {
  device_id: number
  name: string
  type: string
  ip: string | null
  status: Status
  location: string | null
  floor_id: number | null
  building_id: number | null
  up_port: string | null
  peer_port: string | null
  peer_port_idx: number | null
  port_oper: string | null
  port_admin: string | null
  port_speed: number | null
  port_updated_at: string | null
  source: 'manual' | 'lldp' | 'fdb' | null
  confidence: 'high' | 'medium' | 'low' | null
  link_last_seen: string | null
}

export interface SwitchPort {
  if_index: number
  name: string | null
  oper_status: string | null
  admin_status: string | null
  speed_mbps: number | null
  errors: number | null
  updated_at: string | null
  device_id: number | null
  device_name: string | null
  device_type: string | null
  device_status: Status | null
  source: string | null
  uplink: boolean
  point_number: string | null
}

export interface ScenePoint {
  id: number
  point_number: string
  x: number
  z: number
  occupancy: Occupancy
}

export interface Scene {
  floor: {
    id: number
    level: number
    name: string
    height: number
    building_id: number
    width: number
    depth: number
    model_file: string | null
    plan_image: string | null
    plan_x: number
    plan_z: number
    plan_w: number | null
    plan_d: number | null
    plan_opacity: number
  }
  rooms: Room[]
  devices: SceneDevice[]
  points: ScenePoint[]
  shapes: Shape[]
  links: SceneLink[]
}

export interface NetworkPoint {
  id: number
  point_number: string
  building_id: number | null
  floor_id: number | null
  room_id: number | null
  wall_position: string | null
  pos_x: number | null
  pos_z: number | null
  switch_device_id: number | null
  switch_port_index: number | null
  patch_panel: string | null
  patch_panel_port: string | null
  vlan: number | null
  mac: string | null
  ip: string | null
  connected_device_id: number | null
  duplex: string | null
  socket_occupied: boolean | null
  cable_connected: boolean | null
  reserved: boolean
  faulty: boolean
  is_simulated: boolean
  notes: string | null
  switch_name: string | null
  switch_ip: string | null
  switch_status: Status | null
  port_name: string | null
  link_status: string | null
  admin_status: string | null
  speed_mbps: number | null
  last_seen: string | null
  connected_device_name: string | null
  floor_level: number | null
  room_number: string | null
  occupancy: Occupancy
}

export interface Alert {
  id: number
  device_id: number | null
  device_name: string | null
  device_ip: string | null
  location: string | null
  type: string
  severity: Severity
  title: string
  description: string | null
  root_cause: string | null
  status: 'open' | 'acknowledged' | 'resolved'
  assigned_to: number | null
  assigned_name: string | null
  resolution_notes: string | null
  occurrences: number
  source: 'real' | 'simulated'
  first_at: string
  last_at: string
  resolved_at: string | null
  /** set when root-cause correlation grouped this alert under an upstream failure */
  parent_alert_id?: number | null
  child_count?: number
  child_active?: number
}

export interface EventRow {
  time: string
  device_id: number | null
  device_name: string | null
  kind: string
  severity: number | null
  remote_ip: string | null
  message: string
  source: string
}

export interface Credential {
  id: number
  name: string
  kind: string
  created_at: string
  in_use: number
}

export interface CountRow {
  key: string
  total: number
  up: number
}
