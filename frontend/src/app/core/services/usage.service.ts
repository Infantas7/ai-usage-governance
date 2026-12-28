import { Injectable } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import { EventsResponse, SummaryResponse } from '../models/usage.models';

@Injectable({ providedIn: 'root' })
export class UsageService {
  private readonly baseUrl = 'http://localhost:8080';

  constructor(private readonly http: HttpClient) {}

  getSummary(developerId: string, month?: string): Observable<SummaryResponse> {
    let params = new HttpParams();
    if (month) {
      params = params.set('month', month);
    }
    return this.http.get<SummaryResponse>(
      `${this.baseUrl}/developers/${encodeURIComponent(developerId)}/summary`,
      { params }
    );
  }

  getEvents(developerId: string, limit = 20): Observable<EventsResponse> {
    const params = new HttpParams().set('limit', String(limit));
    return this.http.get<EventsResponse>(
      `${this.baseUrl}/developers/${encodeURIComponent(developerId)}/events`,
      { params }
    );
  }
}
