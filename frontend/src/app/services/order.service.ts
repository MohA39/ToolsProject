import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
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

export const STATUSES = [
  'Pending',
  'Assigned',
  'Picked Up',
  'In Transit',
  'Delivered',
  'Cancelled'
];

@Injectable({ providedIn: 'root' })
export class OrderService {
  constructor(private http: HttpClient) {}

  create(data: CreateOrderData): Observable<Order> {
    return this.http.post<Order>(`${API_URL}/orders`, data);
  }

  getMyOrders(): Observable<Order[]> {
    return this.http.get<Order[]>(`${API_URL}/orders/my`);
  }

  getAll(): Observable<Order[]> {
    return this.http.get<Order[]>(`${API_URL}/orders`);
  }

  updateStatus(id: number, status: string): Observable<Order> {
    return this.http.put<Order>(`${API_URL}/orders/${id}/status`, { status });
  }

  delete(id: number): Observable<void> {
    return this.http.delete<void>(`${API_URL}/orders/${id}`);
  }
}
