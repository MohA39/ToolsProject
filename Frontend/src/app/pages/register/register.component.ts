import { ChangeDetectorRef, Component, inject } from '@angular/core';
import { finalize } from 'rxjs';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { AuthService, RegisterData } from '../../services/auth.service';

@Component({
  selector: 'app-register',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterLink],
  template: `
    <div class="page center">
      <img src="assets/mascot.png" alt="" height="120">
      <h1 class="script">Create account</h1>

      <form #formElement="ngForm" (ngSubmit)="submit()">
        <div class="field">
          <label for="role">Register as</label>
          <select id="role" name="role" [(ngModel)]="form.role" required>
            <option value="user">Customer</option>
            <option value="courier">Courier</option>
          </select>
        </div>

        <div class="field">
          <label for="name">Name</label>
          <input id="name" name="name" [(ngModel)]="form.name"
                 required minlength="2" autocomplete="name">
        </div>

        <div class="field">
          <label for="email">Email</label>
          <input id="email" name="email" type="email"
                 [(ngModel)]="form.email" required email autocomplete="email">
        </div>

        <div class="field">
          <label for="phone">Phone</label>
          <input id="phone" name="phone" type="tel"
                 [(ngModel)]="form.phone" required
                 pattern="[0-9+() -]{8,20}" autocomplete="tel">
        </div>

        <div class="field">
          <label for="password">Password</label>
          <input id="password" name="password" type="password"
                 [(ngModel)]="form.password" required minlength="8" maxlength="72"
                 autocomplete="new-password">
          <small>Use 8–72 characters, including a letter and a number.</small>
        </div>

        <p class="error" *ngIf="error">{{ error }}</p>
        <button class="btn" type="submit"
                [disabled]="formElement.invalid || loading">
          {{ loading ? 'Creating account...' : 'Sign up' }}
        </button>
      </form>

      <p>Already have an account? <a routerLink="/login">Log in</a></p>
    </div>
  `
})
export class RegisterComponent {
  private readonly changeDetector = inject(ChangeDetectorRef);
    form: RegisterData = { role: 'user', name: '', email: '', phone: '', password: '' };
    error = '';
    loading = false;

  constructor(private auth: AuthService, private router: Router) {}

  submit(): void {
    if (this.loading) return;

    this.loading = true;
    this.error = '';

    this.auth.register(this.form).pipe(
      finalize(() => this.changeDetector.markForCheck())
    ).subscribe({
      next: () => this.router.navigate(['/login']),
      error: err => {
        this.error = err.error?.error || err.error?.message || 'Could not create the account. Please try again.';
        this.loading = false;
      }
    });
  }
}
