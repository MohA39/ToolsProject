import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { EMPTY, Observable, expand, map, reduce } from 'rxjs';
import { API_URL } from './api.config';

export type AssignmentStatus = 'Unassigned' | 'Awaiting response' | 'Accepted';

// General order information
export interface Order {
  id: number;
  pickupLocation: string;
  dropoffLocation: string;
  packageDetails: string;
  deliveryTime: string;
  status: string;
  courierId: number | null;
  assignmentStatus: AssignmentStatus;
}

// Information needed when creating an order
export interface CreateOrderData {
  pickupLocation: string;
  dropoffLocation: string;
  packageDetails: string;
  deliveryTime: string;
}

// Courier information returned by the backend
export interface CourierInfo {
  id: number;
  name: string;
  contact: string;
}
// Admin view of courier information
export interface AdminCourier {
  id: number;
  name: string;
  email: string;
  phone: string;
  activeOrders: number;
}

// Admin view of courier assignment information
export interface AdminOrder extends Order {
  courierId: number | null;
}

// An order with additional courier information
export interface OrderDetails extends Order {
  courier: CourierInfo | null;
}

// Backend status → Frontend status
const STATUS_LABELS: Record<string, string> = {
  PENDING: 'Pending',
  PICKED_UP: 'Picked Up',
  IN_TRANSIT: 'In Transit',
  DELIVERED: 'Delivered',
  CANCELLED: 'Cancelled'
};

const ASSIGNMENT_LABELS: Record<string, AssignmentStatus> = {
  UNASSIGNED: 'Unassigned',
  PENDING: 'Awaiting response',
  ACCEPTED: 'Accepted'
};

export const STATUSES = Object.values(STATUS_LABELS);
export const ASSIGNMENT_STATUSES = Object.values(ASSIGNMENT_LABELS);

// Order format returned by backend
interface ApiOrder {
  id: number;
  pickup_location: string;
  dropoff_location: string;
  package_details: string;
  delivery_time: string;
  status: string;
  courier_id: number | null;
  assignment_status: string;
}

// Detailed order response from backend
interface ApiOrderDetails extends ApiOrder {
  courier: {
    id: number;
    name: string;
    phone: string;
  } | null;
}

// Paginated response
interface OrderPage {
  orders: ApiOrder[];
  page: number;
  limit: number;
  total: number;
}

// Courier format returned by backend
interface ApiCourier {
  id: number;
  name: string;
  email: string;
  phone: string;
  active_orders: number;
}

// Convert backend format to Angular format
function fromApi(order: ApiOrder): Order {
  return {
    id: order.id,
    pickupLocation: order.pickup_location,
    dropoffLocation: order.dropoff_location,
    packageDetails: order.package_details,
    deliveryTime: order.delivery_time,
    status: STATUS_LABELS[order.status] ?? order.status,
    courierId: order.courier_id,
    assignmentStatus: ASSIGNMENT_LABELS[order.assignment_status] ?? order.assignment_status
  };
}

@Injectable({
  providedIn: 'root'
})
export class OrderService {

  constructor(private http: HttpClient) {}

  // Feature Request: Create Order
  create(data: CreateOrderData): Observable<Order> {

    return this.http.post<{ order: ApiOrder }>(
      `${API_URL}/orders`,
      {
        pickup_location: data.pickupLocation,
        dropoff_location: data.dropoffLocation,
        package_details: data.packageDetails,
        delivery_time: new Date(data.deliveryTime).toISOString()
      }
    ).pipe(
      map(response => fromApi(response.order))
    );
  }

  // Feature Request: Get My Orders
  getMyOrders(): Observable<Order[]> {

    return this.getOrders(
      `${API_URL}/orders/my-orders`
    );
  }

  // Feature Request: Get Order Details
  getOrderDetails(id: number): Observable<OrderDetails> {

    return this.http.get<{ order: ApiOrderDetails }>(
      `${API_URL}/orders/${id}`
    ).pipe(
      map(response => {

        const order = response.order;

        return {
          ...fromApi(order),

          courier: order.courier
            ? {
                id: order.courier.id,
                name: order.courier.name,
                contact: order.courier.phone
              }
            : null
        };

      })
    );
  }

  // Feature Request: Cancel pending order
  cancelOrder(id: number): Observable<Order> {

    return this.http.post<{ order: ApiOrder }>(
      `${API_URL}/orders/${id}/cancel`,
      {}
    ).pipe(
      map(response => fromApi(response.order))
    );
  }

  // Feature Request: Get courier assigned orders
  getCourierOrders(): Observable<Order[]> {
    return this.getOrders(`${API_URL}/courier/orders`);
  }

  // Feature Request: Accept or decline assigned order
  respondToAssignment(id: number, decision: 'accept' | 'decline'): Observable<Order> {
    return this.http.patch<{ order: ApiOrder }>(`${API_URL}/courier/orders/${id}/response`, { response: decision }).pipe(map(response => fromApi(response.order)));
  }

  // Feature request: Update courier order status
  updateCourierStatus(id: number, status: 'Picked Up' | 'In Transit' | 'Delivered'): Observable<Order> {

    const apiStatus = Object.keys(STATUS_LABELS).find(
      key => STATUS_LABELS[key] === status
    );

    return this.http.patch<{ order: ApiOrder }>(
      `${API_URL}/courier/orders/${id}/status`,
      { status: apiStatus ?? status }
    ).pipe(
      map(response => fromApi(response.order))
    );
  }

  // Feature request: Get assignment orders (admin)
  getAdminAssignmentOrders(): Observable<AdminOrder[]> {
    const url = `${API_URL}/admin/orders`;

    const getPage = (page: number) =>
      this.http.get<OrderPage>(url, {
        params: { page, limit: 100 }
      });

    return getPage(1).pipe(
      expand(page =>
        page.page * page.limit < page.total
          ? getPage(page.page + 1)
          : EMPTY
      ),
      reduce(
        (orders, page) => orders.concat(
          page.orders.map(order => ({
            ...fromApi(order),
            courierId: order.courier_id ?? null
          }))
        ),
        [] as AdminOrder[]
      )
    );
  }

  // Feature request: Get available couriers (admin)
  getCouriers(): Observable<AdminCourier[]> {
    return this.http.get<{ couriers: ApiCourier[] }>(
      `${API_URL}/admin/couriers`
    ).pipe(
      map(response => response.couriers.map(courier => ({
        id: courier.id,
        name: courier.name,
        email: courier.email,
        phone: courier.phone,
        activeOrders: courier.active_orders
      })))
    );
  }

  // Feature request: Assign or reassign a courier (admin)
  assignCourier(orderId: number, courierId: number): Observable<Order> {
    return this.http.post<{ order: ApiOrder }>(
      `${API_URL}/admin/orders/${orderId}/assign`,
      { courier_id: courierId }
    ).pipe(
      map(response => fromApi(response.order))
    );
  }

  // Feature Request: Get all orders (admin)
  getAll(): Observable<Order[]> {
    return this.getOrders(
      `${API_URL}/admin/orders`
    );
  }

  // Feature Request: Update order status (admin)
  updateStatus(id: number, status: string): Observable<Order> {

    const apiStatus = Object.keys(STATUS_LABELS).find(
      key => STATUS_LABELS[key] === status
    );

    return this.http.patch<{ order: ApiOrder }>(
      `${API_URL}/admin/orders/${id}/status`,
      {
        status: apiStatus ?? status
      }
    ).pipe(
      map(response => fromApi(response.order))
    );
  }

  // Feature Request: Delete Order (admin)
  delete(id: number): Observable<void> {

    return this.http.delete<void>(
      `${API_URL}/admin/orders/${id}`
    );
  }

  // Shared helper for paginated order lists
  private getOrders(url: string): Observable<Order[]> {

    const getPage = (page: number) =>
      this.http.get<OrderPage>(url, {
        params: { page, limit: 100 }
      });

    return getPage(1).pipe(

      expand(page =>
        page.page * page.limit < page.total
          ? getPage(page.page + 1)
          : EMPTY
      ),

      reduce(
        (orders, page) =>
          orders.concat(page.orders.map(fromApi)),
        [] as Order[]
      )

    );
  }
}