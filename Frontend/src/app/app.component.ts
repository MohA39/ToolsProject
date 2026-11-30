import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { AuthService } from './services/auth.service';

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [CommonModule, RouterOutlet, RouterLink, RouterLinkActive],
  template: `
    <nav *ngIf="auth.isLoggedIn()" class="nav">
      <img src="assets/star.png" alt="Starship logo" class="nav-logo">

      <div class="nav-links">
        <ng-container *ngIf="auth.role() === 'user'">
          <a routerLink="/create-order" routerLinkActive="active" class="nav-button">New Order</a>
          <a routerLink="/my-orders" routerLinkActive="active" class="nav-button">My Orders</a>
        </ng-container>

        <ng-container *ngIf="auth.role() === 'admin'">
          <a routerLink="/admin/orders" routerLinkActive="active" class="nav-button">Manage Orders</a>
          <a routerLink="/admin/courier-assignments" routerLinkActive="active" class="nav-button">Courier Assignments</a>
        </ng-container>

        <ng-container *ngIf="auth.role() === 'courier'">
          <a routerLink="/courier/assigned-orders" routerLinkActive="active" class="nav-button">Assigned Orders</a>
        </ng-container>
      </div>

      <button type="button" class="logout-btn" (click)="logout()">Log out</button>
    </nav>

    <router-outlet></router-outlet>
  `,
  styles: [`
    .nav {
      display: flex;
      align-items: center;
      gap: 24px;
      padding: 14px 32px;
      background: #fff;
      box-shadow: 0 1px 6px rgba(43, 58, 120, 0.1);
    }

    .nav-logo {
      width: 40px;
      height: 40px;
      object-fit: contain;
    }

    .nav-links {
      display: flex;
      align-items: center;
      flex-wrap: wrap;
      gap: 12px;
    }

    .nav-button {
      display: inline-block;
      padding: 12px 18px;
      border-radius: 12px;
      color: #2b3a78;
      background: #f9f7f2;
      text-decoration: none;
      font-family: 'Nunito', sans-serif;
      font-size: 14px;
      font-weight: 800;
      transition: background 0.2s;
    }

    .nav-button:hover {
      background: #fff0b6;
    }

    .nav-button.active {
      background: #ffd02e;
      color: #2b3a78;
    }

    .logout-btn {
      margin-left: auto;
      padding: 12px 22px;
      border: none;
      border-radius: 16px;
      background: #2b3a78;
      color: white;
      font-family: 'Nunito', sans-serif;
      font-size: 15px;
      font-weight: 800;
      cursor: pointer;
      white-space: nowrap;
    }

    .logout-btn:hover {
      background: #394c98;
    }

    @media (max-width: 650px) {
      .nav {
        padding: 12px 16px;
        gap: 12px;
        flex-wrap: wrap;
      }

      .nav-links {
        order: 3;
        width: 100%;
      }

      .nav-button {
        font-size: 13px;
        padding: 10px 14px;
      }
    }
  `]
})
export class AppComponent {
  constructor(public auth: AuthService, private router: Router) {}

  logout(): void {
    this.auth.logout();
    this.router.navigate(['/login']);
  }
}