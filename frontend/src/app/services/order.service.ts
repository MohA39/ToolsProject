import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { EMPTY, Observable, expand, map, reduce } from 'rxjs';
import { API_URL } from './api.config';

export interface Order {
  id: number;
  pickupLocation: string;
  dropoffLocation: string;
  packageDetails: string;
  deliveryTime: string;
  status: string;
}

export interface CreateOrderData {
  pickupLocation: string;
  dropoffLocation: string;
  packageDetails: string;
  deliveryTime: string;
}

const STATUS_LABELS: Record<string, string> = {
  PENDING: 'Pending',
  PICKED_UP: 'Picked Up',
  IN_TRANSIT: 'In Transit',
  DELIVERED: 'Delivered',
  CANCELLED: 'Cancelled'
};

export const STATUSES = Object.values(STATUS_LABELS);

interface ApiOrder {
  id: number;
  pickup_location: string;
  dropoff_location: string;
  package_details: string;
  delivery_time: string;
  status: string;
}

interface OrderPage {
  orders: ApiOrder[];
  page: number;
  limit: number;
  total: number;
}

function fromApi(order: ApiOrder): Order {
  return {
    id: order.id,
    pickupLocation: order.pickup_location,
    dropoffLocation: order.dropoff_location,
    packageDetails: order.package_details,
    deliveryTime: order.delivery_time,
    status: STATUS_LABELS[order.status] ?? order.status
  };
}

@Injectable({ providedIn: 'root' })
export class OrderService {
  constructor(private http: HttpClient) {}

  create(data: CreateOrderData): Observable<Order> {
    return this.http.post<{ order: ApiOrder }>(`${API_URL}/orders`, {
      pickup_location: data.pickupLocation,
      dropoff_location: data.dropoffLocation,
      package_details: data.packageDetails,
      delivery_time: new Date(data.deliveryTime).toISOString()
    }).pipe(map(response => fromApi(response.order)));
  }

  getMyOrders(): Observable<Order[]> {
    return this.getOrders(`${API_URL}/orders/my-orders`);
  }

  getAll(): Observable<Order[]> {
    return this.getOrders(`${API_URL}/admin/orders`);
  }

  updateStatus(id: number, status: string): Observable<Order> {
    const apiStatus = Object.keys(STATUS_LABELS).find(key => STATUS_LABELS[key] === status);
    return this.http.patch<{ order: ApiOrder }>(`${API_URL}/admin/orders/${id}/status`, {
      status: apiStatus ?? status
    }).pipe(map(response => fromApi(response.order)));
  }

  delete(id: number): Observable<void> {
    return this.http.delete<void>(`${API_URL}/admin/orders/${id}`);
  }

  private getOrders(url: string): Observable<Order[]> {
    const getPage = (page: number) => this.http.get<OrderPage>(url, {
      params: { page, limit: 100 }
    });
    return getPage(1).pipe(
      expand(page => page.page * page.limit < page.total ? getPage(page.page + 1) : EMPTY),
      reduce((orders, page) => orders.concat(page.orders.map(fromApi)), [] as Order[])
    );
  }
}
